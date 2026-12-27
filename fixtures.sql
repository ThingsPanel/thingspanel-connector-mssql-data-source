-- Synthetic fixture for an isolated, explicitly authorized SQL Server test database only.
CREATE TABLE dbo.tp_test_meters (device_id nvarchar(128) PRIMARY KEY, temperature float, enabled bit);
INSERT INTO dbo.tp_test_meters (device_id,temperature,enabled) VALUES ('meter-a',24.2,1),('meter-b',NULL,0);
-- Connector itself performs no CREATE or INSERT; DBA sets an independent SELECT-only user before testing.
