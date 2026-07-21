-- Smart Home schema. Applied automatically on first boot by EnsureSchema (db.go),
-- which only runs this file when the device_states table doesn't exist yet.

CREATE TABLE device_states (
    id          SERIAL PRIMARY KEY,
    room        VARCHAR(50)  NOT NULL DEFAULT 'demo',
    device      VARCHAR(100) NOT NULL,
    state       VARCHAR(10)  NOT NULL CHECK (state IN ('on', 'off')),
    updated_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_device_states_device ON device_states (device);
CREATE INDEX idx_device_states_updated ON device_states (updated_at DESC);
