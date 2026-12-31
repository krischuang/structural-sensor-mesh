CREATE TABLE IF NOT EXISTS readings (
    id              TEXT PRIMARY KEY,
    sensor_id       TEXT NOT NULL,
    structure_id    TEXT NOT NULL,
    metric          TEXT NOT NULL,
    value           DOUBLE PRECISION NOT NULL,
    recorded_at     TIMESTAMPTZ NOT NULL,
    flagged         BOOLEAN NOT NULL DEFAULT FALSE,
    triggered_rules TEXT[] NOT NULL DEFAULT '{}'
);

CREATE INDEX IF NOT EXISTS idx_readings_sensor_recorded_at ON readings (sensor_id, recorded_at DESC);
CREATE INDEX IF NOT EXISTS idx_readings_structure_id ON readings (structure_id);

CREATE TABLE IF NOT EXISTS alerts (
    id              TEXT PRIMARY KEY,
    sensor_id       TEXT NOT NULL,
    structure_id    TEXT NOT NULL,
    triggered_rules TEXT[] NOT NULL DEFAULT '{}',
    value           DOUBLE PRECISION NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_alerts_structure_id ON alerts (structure_id, created_at DESC);
