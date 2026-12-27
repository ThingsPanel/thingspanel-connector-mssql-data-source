package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"net"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	mysql "github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
)

var fieldRE = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,63}$`)

const rowLimit = 10000

func Schema() map[string]any {
	return map[string]any{"type": "object", "required": []string{"source_id", "driver", "address", "database", "username", "password", "table", "id_column", "columns"}, "properties": map[string]any{
		"driver": map[string]any{"type": "string", "enum": []string{"postgres", "mysql"}, "title": "DB type"}, "address": map[string]any{"type": "string", "title": "Database host:port"}, "database": map[string]any{"type": "string"}, "username": map[string]any{"type": "string"}, "password": map[string]any{"type": "string", "format": "password"}, "table": map[string]any{"type": "string", "title": "table or schema.table (ASCII identifiers)"}, "id_column": map[string]any{"type": "string", "title": "Unique device-ID column"}, "columns": map[string]any{"type": "string", "title": "Comma-separated telemetry columns"}, "allow_cleartext": map[string]any{"type": "boolean", "default": false, "title": "Permit unencrypted connection only on trusted private network"}}}
}
func Discover(ctx context.Context, cfg map[string]any) ([]Device, error) {
	m, e := Collect(ctx, cfg)
	if e != nil {
		return nil, e
	}
	out := make([]Device, 0, len(m))
	for id := range m {
		out = append(out, Device{ID: id, Name: id, Description: "Database snapshot row"})
	}
	return out, nil
}
func Collect(ctx context.Context, cfg map[string]any) (map[string]map[string]any, error) {
	q, cols, e := selectQuery(cfg)
	if e != nil {
		return nil, e
	}
	db, e := openDB(cfg)
	if e != nil {
		return nil, e
	}
	defer db.Close()
	return collectDB(ctx, db, q, cols)
}
func openDB(cfg map[string]any) (*sql.DB, error) {
	addr := value(cfg, "address")
	host, port, e := net.SplitHostPort(addr)
	if e != nil || host == "" || port == "" {
		return nil, errors.New("address must be host:port")
	}
	user := value(cfg, "username")
	database := value(cfg, "database")
	pass, _ := cfg["password"].(string)
	if user == "" || database == "" || pass == "" {
		return nil, errors.New("database credentials required")
	}
	clear, _ := cfg["allow_cleartext"].(bool)
	switch value(cfg, "driver") {
	case "postgres":
		c, e := pgx.ParseConfig("sslmode=disable")
		if e != nil {
			return nil, errors.New("cannot initialize PostgreSQL config")
		}
		c.Host = host
		var p uint16
		if _, e = fmt.Sscanf(port, "%d", &p); e != nil || fmt.Sprint(p) != port || p == 0 {
			return nil, errors.New("invalid port")
		}
		c.Port = p
		c.Database = database
		c.User = user
		c.Password = pass
		c.ConnectTimeout = 5 * time.Second
		c.Fallbacks = nil
		if !clear {
			tc, e := pgx.ParseConfig("host=" + quoteConn(host) + " sslmode=verify-full")
			if e != nil {
				return nil, errors.New("cannot initialize PostgreSQL TLS")
			}
			c.TLSConfig = tc.TLSConfig
		}
		return stdlib.OpenDB(*c), nil
	case "mysql":
		c := mysql.NewConfig()
		c.Net = "tcp"
		c.Addr = addr
		c.User = user
		c.Passwd = pass
		c.DBName = database
		c.Timeout = 5 * time.Second
		c.ReadTimeout = 10 * time.Second
		c.WriteTimeout = 10 * time.Second
		c.ParseTime = true
		if !clear {
			c.TLSConfig = "true"
		}
		connector, e := mysql.NewConnector(c)
		if e != nil {
			return nil, errors.New("invalid MySQL config")
		}
		return sql.OpenDB(connector), nil
	default:
		return nil, errors.New("driver must be postgres or mysql")
	}
}
func quoteConn(s string) string {
	return "'" + strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(s) + "'"
}
func selectQuery(cfg map[string]any) (string, []string, error) {
	driver := value(cfg, "driver")
	quote := `"`
	if driver == "mysql" {
		quote = "`"
	} else if driver != "postgres" {
		return "", nil, errors.New("unsupported SQL driver")
	}
	qi := func(v string) (string, bool) {
		if !fieldRE.MatchString(v) {
			return "", false
		}
		return quote + v + quote, true
	}
	var table []string
	parts := strings.Split(value(cfg, "table"), ".")
	if len(parts) > 2 {
		return "", nil, errors.New("invalid table")
	}
	for _, p := range parts {
		v, ok := qi(p)
		if !ok {
			return "", nil, errors.New("invalid table identifier")
		}
		table = append(table, v)
	}
	id := value(cfg, "id_column")
	qID, ok := qi(id)
	if !ok {
		return "", nil, errors.New("invalid id column")
	}
	cols := []string{id}
	projected := []string{qID}
	used := map[string]bool{id: true}
	for _, k := range strings.Split(value(cfg, "columns"), ",") {
		k = strings.TrimSpace(k)
		v, ok := qi(k)
		if !ok || used[k] {
			return "", nil, errors.New("invalid or duplicate telemetry column")
		}
		used[k] = true
		cols = append(cols, k)
		projected = append(projected, v)
	}
	if len(cols) > 129 {
		return "", nil, errors.New("too many columns")
	}
	return "SELECT " + strings.Join(projected, ", ") + " FROM " + strings.Join(table, ".") + " ORDER BY " + qID + " LIMIT 10001", cols, nil
}
func collectDB(ctx context.Context, db *sql.DB, q string, cols []string) (map[string]map[string]any, error) {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	tx, e := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if e != nil {
		return nil, errors.New("database read-only transaction failed")
	}
	defer tx.Rollback()
	rows, e := tx.QueryContext(ctx, q)
	if e != nil {
		return nil, errors.New("database read query failed")
	}
	defer rows.Close()
	out := map[string]map[string]any{}
	for rows.Next() {
		if len(out) >= rowLimit {
			return nil, errors.New("database row limit exceeded")
		}
		v := make([]any, len(cols))
		p := make([]any, len(cols))
		for i := range p {
			p[i] = &v[i]
		}
		if e = rows.Scan(p...); e != nil {
			return nil, errors.New("database row scan failed")
		}
		id, e := deviceID(v[0])
		if e != nil || out[id] != nil {
			return nil, errors.New("invalid or duplicate device ID")
		}
		m := map[string]any{}
		for i := 1; i < len(cols); i++ {
			if v[i] == nil {
				continue
			}
			x, e := scalar(v[i])
			if e != nil {
				return nil, e
			}
			m[cols[i]] = x
		}
		if len(m) == 0 {
			return nil, errors.New("row contains no telemetry")
		}
		out[id] = m
	}
	if e = rows.Err(); e != nil {
		return nil, errors.New("database read interrupted")
	}
	rows.Close()
	if e = tx.Commit(); e != nil {
		return nil, errors.New("database read commit failed")
	}
	return out, nil
}
func deviceID(v any) (string, error) {
	var s string
	switch t := v.(type) {
	case string:
		s = t
	case []byte:
		s = string(t)
	case int64:
		s = fmt.Sprint(t)
	default:
		return "", errors.New("ID must be textual or integer")
	}
	if strings.TrimSpace(s) == "" || len(s) > 128 || !utf8.ValidString(s) {
		return "", errors.New("invalid ID")
	}
	return s, nil
}
func scalar(v any) (any, error) {
	switch t := v.(type) {
	case bool, int64:
		return t, nil
	case float64:
		if math.IsNaN(t) || math.IsInf(t, 0) {
			return nil, errors.New("nonfinite float")
		}
		return t, nil
	case time.Time:
		return t.UTC().Format(time.RFC3339Nano), nil
	case []byte:
		if utf8.Valid(t) && len(t) <= 65536 {
			return string(t), nil
		}
	case string:
		if utf8.ValidString(t) && len(t) <= 65536 {
			return t, nil
		}
	}
	return nil, errors.New("unsupported or oversized telemetry type; cast with a read-only view")
}
