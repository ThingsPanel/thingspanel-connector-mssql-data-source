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

	_ "github.com/microsoft/go-mssqldb"
	"net/url"
	"strconv"
)

var fieldRE = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,63}$`)

const rowLimit = 10000

func Schema() map[string]any {
	return map[string]any{"type": "object", "required": []string{"source_id", "address", "database", "username", "password", "table", "id_column", "columns"}, "properties": map[string]any{
		"address": map[string]any{"type": "string", "title": "Database host:port"}, "database": map[string]any{"type": "string"}, "username": map[string]any{"type": "string"}, "password": map[string]any{"type": "string", "format": "password"}, "table": map[string]any{"type": "string", "title": "table or schema.table (ASCII identifiers)"}, "id_column": map[string]any{"type": "string", "title": "Unique device-ID column"}, "columns": map[string]any{"type": "string", "title": "Comma-separated telemetry columns"}}}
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
func connectionURL(cfg map[string]any) (string, error) {
	addr := value(cfg, "address")
	host, po, e := net.SplitHostPort(addr)
	port, ep := strconv.ParseUint(po, 10, 16)
	if e != nil || ep != nil || host == "" || port == 0 {
		return "", errors.New("address must be valid host:port")
	}
	user, database := value(cfg, "username"), value(cfg, "database")
	pass, _ := cfg["password"].(string)
	if user == "" || database == "" || pass == "" {
		return "", errors.New("database credentials required")
	}
	q := url.Values{"database": {database}, "encrypt": {"true"}, "TrustServerCertificate": {"false"}, "connection timeout": {"5"}, "ApplicationIntent": {"ReadOnly"}}
	u := url.URL{Scheme: "sqlserver", Host: addr, User: url.UserPassword(user, pass), RawQuery: q.Encode()}
	return u.String(), nil
}
func openDB(cfg map[string]any) (*sql.DB, error) {
	u, e := connectionURL(cfg)
	if e != nil {
		return nil, e
	}
	db, e := sql.Open("sqlserver", u)
	if e != nil {
		return nil, errors.New("SQL Server configuration failed")
	}
	return db, nil
}
func selectQuery(cfg map[string]any) (string, []string, error) {
	qi := func(v string) (string, bool) {
		if !fieldRE.MatchString(v) {
			return "", false
		}
		return "[" + v + "]", true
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
	return "SELECT TOP (10001) " + strings.Join(projected, ", ") + " FROM " + strings.Join(table, ".") + " ORDER BY " + qID, cols, nil
}
func collectDB(ctx context.Context, db *sql.DB, q string, cols []string) (map[string]map[string]any, error) {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	rows, e := db.QueryContext(ctx, q)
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
