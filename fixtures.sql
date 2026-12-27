-- Run only in an isolated test database, never production.
CREATE TABLE tp_fixture_meter (device_id VARCHAR(64) PRIMARY KEY, temperature DOUBLE PRECISION, enabled BOOLEAN);
INSERT INTO tp_fixture_meter VALUES ('meter-a',24.2,TRUE), ('meter-b',19.5,FALSE);
