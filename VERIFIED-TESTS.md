# Verified locally 2026-12-27

Go 1.25.5/Linux amd64. `go mod tidy` completed with standard Go checksum verification; `go test -p 1 -count=1 -v ./...` PASS 6/6; `go build -p 1 -buildvcs=false .` exit 0 (binary outside repo).

- TestSelectAndRead verifies exact generated SQL Server SELECT TOP query, mock result mapping and injection rejection.
- TestConfig verifies TLS options, read intent and the native registered driver configuration.
- TestDuplicate verifies duplicate asset IDs rejected.
- TestNativeTDSPrelogin accepts a local synthetic TCP connection and checks actual driver's initial TDS packet type (PRELOGIN 0x12). The local server deliberately stops before login/SQL execution; this is protocol initiation, not a full TDS server simulation.
- TestSDKHealthAndForm checks SDK health and forms and no write commands.
- TestBindingLifecycle checks managed service binding lifecycle.

No actual SQL Server, TLS/authentication handshake, live SELECT, target MQTT/UI, signed installation or Docker image tested. Not ODBC; host lacks ODBC development headers and installed vendor drivers. Dedicated approved SQL read-only account and selected view remain necessary. Native dependency go-mssqldb BSD-3-Clause license included separately; SDK and other dependency license review pending.
