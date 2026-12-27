# Verification record — SQL data source

Date: 2026-12-27 UTC; Linux amd64, Go 1.25.5; SDK v1.1.0.

- `go test -p 1 -count=1 -v ./...`: PASS (5 tests). PostgreSQL SQL construction and database/sql mock row mapping/transaction, duplicate/injection rejection, MySQL SELECT construction + both native driver unopened connection configurations, SDK health/form, binding reconciliation.
- `go build -buildvcs=false -p 1 -o /tmp/tp-growth-sql-data-source .`: PASS. VCS stamping disabled only because outer development workspace is not valid Git worktree.
- Actual compiled binary local GET /health returned plugin identity and GET /api/v1/form/config returned schema: PASS.
- Not covered: running actual PostgreSQL/MySQL, TLS handshakes to vendor DBs, runtime telemetry into ThingsPanel, Docker build/signed install/UI. No production claim. The local SQL fixture is database/sql mock; `fixtures.sql` is provided for subsequent isolated database acceptance.

Test output:
```text
=== RUN   TestSelectAndReadOnlyQuery
--- PASS: TestSelectAndReadOnlyQuery (0.00s)
=== RUN   TestDuplicateFailure
--- PASS: TestDuplicateFailure (0.00s)
=== RUN   TestMySQLSelectAndOpenConfig
--- PASS: TestMySQLSelectAndOpenConfig (0.00s)
=== RUN   TestSDKHealthAndForm
--- PASS: TestSDKHealthAndForm (0.01s)
=== RUN   TestBindingLifecycle
--- PASS: TestBindingLifecycle (0.03s)
PASS
ok  	github.com/ThingsPanel/thingspanel-connector-kit/connectors/sql-data-source	0.078s
build-PASS
```
