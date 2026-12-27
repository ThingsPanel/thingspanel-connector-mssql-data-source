package main

import (
	"context"
	"github.com/DATA-DOG/go-sqlmock"
	"io"
	"net"
	"net/url"
	"regexp"
	"testing"
	"time"
)

func TestSelectAndRead(t *testing.T) {
	cfg := map[string]any{"table": "dbo.meters", "id_column": "device_id", "columns": "temperature,enabled"}
	q, cols, e := selectQuery(cfg)
	if e != nil || q != "SELECT TOP (10001) [device_id], [temperature], [enabled] FROM [dbo].[meters] ORDER BY [device_id]" {
		t.Fatalf("%s %v", q, e)
	}
	db, m, e := sqlmock.New()
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	m.ExpectQuery(regexp.QuoteMeta(q)).WillReturnRows(sqlmock.NewRows(cols).AddRow("m1", 24.2, true).AddRow("m2", nil, false))
	out, e := collectDB(context.Background(), db, q, cols)
	if e != nil || out["m1"]["temperature"] != 24.2 || out["m2"]["enabled"] != false {
		t.Fatal(out, e)
	}
	if e = m.ExpectationsWereMet(); e != nil {
		t.Fatal(e)
	}
	cfg["table"] = "x; DROP TABLE y"
	if _, _, e = selectQuery(cfg); e == nil {
		t.Fatal("SQL injection accepted")
	}
}
func TestConfig(t *testing.T) {
	cfg := map[string]any{"address": "127.0.0.1:1433", "database": "demo", "username": "u", "password": "test-only"}
	raw, e := connectionURL(cfg)
	if e != nil {
		t.Fatal(e)
	}
	u, e := url.Parse(raw)
	if e != nil || u.Query().Get("encrypt") != "true" || u.Query().Get("TrustServerCertificate") != "false" || u.Query().Get("ApplicationIntent") != "ReadOnly" {
		t.Fatal("invalid protection")
	}
	db, e := openDB(cfg)
	if e != nil {
		t.Fatal(e)
	}
	db.Close()
}
func TestDuplicate(t *testing.T) {
	db, m, e := sqlmock.New()
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	m.ExpectQuery("SELECT").WillReturnRows(sqlmock.NewRows([]string{"id", "value"}).AddRow("a", 1).AddRow("a", 2))
	if _, e = collectDB(context.Background(), db, "SELECT", []string{"id", "value"}); e == nil {
		t.Fatal("duplicate accepted")
	}
}

func TestNativeTDSPrelogin(t *testing.T) {
	// Local fixture confirms the actual vendor driver sends native TDS PRELOGIN, not ODBC.
	ln, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer ln.Close()
	got := make(chan byte, 1)
	go func() {
		c, e := ln.Accept()
		if e != nil {
			got <- 0
			return
		}
		defer c.Close()
		_ = c.SetReadDeadline(time.Now().Add(2 * time.Second))
		var h [8]byte
		if _, e = io.ReadFull(c, h[:]); e != nil {
			got <- 0
			return
		}
		got <- h[0]
	}()
	db, e := openDB(map[string]any{"address": ln.Addr().String(), "database": "demo", "username": "viewer", "password": "synthetic"})
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if e = db.PingContext(ctx); e == nil {
		t.Fatal("expected incomplete fixture handshake")
	}
	select {
	case b := <-got:
		if b != 0x12 {
			t.Fatalf("unexpected TDS header %02x", b)
		}
	case <-ctx.Done():
		t.Fatal("no TDS PRELOGIN")
	}
}
