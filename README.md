# ThingsPanel PostgreSQL and MySQL data-source connector (preview)
Apache-2.0 source, read-only snapshot ingestion; not a universal ODBC driver. One configured table/view produces one row per unique device. Uses native PostgreSQL (pgx stdlib) and MySQL (go-sql-driver/mysql) through Go database/sql. No arbitrary SQL input: it constructs a quoted SELECT over validated ASCII identifiers and executes in a read-only transaction.

## Configure
- `source_id`: immutable unique source namespace. `driver`: `postgres` or `mysql`. `address`: explicit host:port, `database`, `username`, `password`.
- `table`: table or `schema.table`; `id_column`: text or integer unique key, and `columns`: comma-delimited telemetry column names. Prefer a read-only view with the latest row per device and explicit field casts. Max 128 fields, 10,000 rows, 64 KiB per text field; nulls omitted. SQL `DECIMAL`/`NUMERIC` values may be strings from a driver, preserving precision; cast to float/double when numeric telemetry is intentionally desired.
- TLS server identity verification by default; trusted private databases may explicitly opt into `allow_cleartext=true`. Install the server CA in the runtime trust store when required. Use database accounts granted SELECT on the intended view only; never use admin credentials.

No arbitrary SQL, write, DDL/DML, CDC, ODBC, Microsoft SQL Server, SQLite, automatic table discovery or historical backfill. Snapshot polling every 10s can be expensive for large tables; limit and index the view. A data read or validation failure rejects the entire snapshot. Vendor database trust and TLS/network authorization are required.

```sh
go test -v ./...
go build -o /tmp/sql-data-source .
CONNECTOR_SERVICE_IDENTIFIER=sql-data-source CONNECTOR_INSTANCE_ID=local CONNECTOR_LISTEN_ADDR=127.0.0.1:9001 /tmp/sql-data-source
curl http://127.0.0.1:9001/health
curl 'http://127.0.0.1:9001/api/v1/form/config?form_type=SVCR'
```
`driver_test.go` uses a database/sql mock fixture to verify actual SQL construction, rows/mapping, read transaction, and duplicate/injection rejection; live PostgreSQL/MySQL server/TLS handshakes are not covered by these mock tests. `runtime_test.go` verifies managed binding reconciliation. See `fixtures.sql` for isolated database acceptance data. Build image and sign catalog before installation; bind rows and verify source changes reach the target ThingsPanel. No live production/service acceptance claimed.

Driver references: [pgx stdlib](https://github.com/jackc/pgx/tree/master/stdlib), [MySQL driver](https://github.com/go-sql-driver/mysql), [Go database/sql](https://pkg.go.dev/database/sql). Runtime scaffolding adapted from ThingsPanel Connector Kit; dependencies retain their own licenses.
