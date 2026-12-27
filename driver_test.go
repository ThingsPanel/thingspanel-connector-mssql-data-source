package main

import (
	"context"
	"github.com/DATA-DOG/go-sqlmock"
	"regexp"
	"testing"
)

func TestSelectAndReadOnlyQuery(t *testing.T) {
	cfg := map[string]any{"driver": "postgres", "table": "public.meters", "id_column": "device_id", "columns": "temperature,enabled"}
	q, cols, e := selectQuery(cfg)
	if e != nil || q != `SELECT "device_id", "temperature", "enabled" FROM "public"."meters" ORDER BY "device_id" LIMIT 10001` {
		t.Fatalf("invalid query: %s %v", q, e)
	}
	db, m, e := sqlmock.New()
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	m.ExpectBegin()
	m.ExpectQuery(regexp.QuoteMeta(q)).WillReturnRows(sqlmock.NewRows(cols).AddRow("meter-a", 24.2, true).AddRow("meter-b", nil, false))
	m.ExpectCommit()
	x, e := collectDB(context.Background(), db, q, cols)
	if e != nil {
		t.Fatal(e)
	}
	if x["meter-a"]["temperature"] != 24.2 || x["meter-b"]["enabled"] != false {
		t.Fatal(x)
	}
	if e = m.ExpectationsWereMet(); e != nil {
		t.Fatal(e)
	}
	cfg["table"] = "meters; DROP TABLE x"
	if _, _, e = selectQuery(cfg); e == nil {
		t.Fatal("identifier attack accepted")
	}
}
func TestDuplicateFailure(t *testing.T) {
	db, m, e := sqlmock.New()
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	m.ExpectBegin()
	m.ExpectQuery("SELECT").WillReturnRows(sqlmock.NewRows([]string{"id", "temp"}).AddRow("a", 2).AddRow("a", 3))
	m.ExpectRollback()
	if _, e = collectDB(context.Background(), db, "SELECT", []string{"id", "temp"}); e == nil {
		t.Fatal("duplicate accepted")
	}
	if e = m.ExpectationsWereMet(); e != nil {
		t.Fatal(e)
	}
}

func TestMySQLSelectAndOpenConfig(t *testing.T) {
	cfg := map[string]any{"driver": "mysql", "table": "meters", "id_column": "id", "columns": "temp", "address": "127.0.0.1:3306", "database": "mockdb", "username": "viewer", "password": "synthetic"}
	q, _, err := selectQuery(cfg)
	if err != nil || q != "SELECT `id`, `temp` FROM `meters` ORDER BY `id` LIMIT 10001" {
		t.Fatalf("bad MySQL query: %v %v", q, err)
	}
	db, err := openDB(cfg)
	if err != nil {
		t.Fatal(err)
	}
	db.Close()
	cfg["driver"] = "postgres"
	cfg["address"] = "127.0.0.1:5432"
	db, err = openDB(cfg)
	if err != nil {
		t.Fatal(err)
	}
	db.Close()
}
