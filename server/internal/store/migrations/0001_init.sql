-- InverterHub — skema awal PostgreSQL.
-- Semua waktu disimpan sebagai TIMESTAMPTZ (UTC). Tanggal energi memakai
-- tanggal lokal perangkat (default Asia/Jakarta).

CREATE TABLE IF NOT EXISTS users (
  id            TEXT PRIMARY KEY,
  name          TEXT NOT NULL,
  email         TEXT NOT NULL,
  password_hash TEXT NOT NULL,
  role          TEXT NOT NULL DEFAULT 'user' CHECK (role IN ('admin', 'user')),
  is_active     BOOLEAN NOT NULL DEFAULT TRUE,
  created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
  last_login_at TIMESTAMPTZ
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_users_email_lower ON users (lower(email));

CREATE TABLE IF NOT EXISTS sessions (
  id           TEXT PRIMARY KEY,          -- SHA-256 dari token cookie
  user_id      TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  expires_at   TIMESTAMPTZ NOT NULL,
  created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
  last_seen_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_sessions_user ON sessions (user_id);
CREATE INDEX IF NOT EXISTS idx_sessions_expiry ON sessions (expires_at);

CREATE TABLE IF NOT EXISTS profiles (
  key          TEXT PRIMARY KEY,
  vendor       TEXT NOT NULL,
  model        TEXT NOT NULL,
  protocol     TEXT NOT NULL DEFAULT 'modbus-rtu',
  baudrate     INTEGER NOT NULL DEFAULT 9600,
  description  TEXT NOT NULL DEFAULT '',
  doc          JSONB NOT NULL,
  builtin      BOOLEAN NOT NULL DEFAULT FALSE,
  created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_profiles_vendor ON profiles (vendor, model);

CREATE TABLE IF NOT EXISTS devices (
  id               TEXT PRIMARY KEY,
  name             TEXT NOT NULL,
  serial           TEXT,
  token_hash       TEXT NOT NULL UNIQUE,
  token_enc        TEXT NOT NULL,
  token_hint       TEXT NOT NULL DEFAULT '',
  profile_key      TEXT NOT NULL REFERENCES profiles(key) ON DELETE RESTRICT,
  location         TEXT NOT NULL DEFAULT '',
  timezone         TEXT NOT NULL DEFAULT 'Asia/Jakarta',
  status           TEXT NOT NULL DEFAULT 'offline' CHECK (status IN ('online', 'offline', 'stale')),
  last_seen_at     TIMESTAMPTZ,
  poll_interval_sec INTEGER NOT NULL DEFAULT 30,
  rated_w          DOUBLE PRECISION NOT NULL DEFAULT 0,
  alert_config     JSONB NOT NULL DEFAULT '{}'::jsonb,
  metadata         JSONB NOT NULL DEFAULT '{}'::jsonb,
  created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_devices_serial ON devices (serial) WHERE serial IS NOT NULL AND serial <> '';
CREATE INDEX IF NOT EXISTS idx_devices_profile ON devices (profile_key);
CREATE INDEX IF NOT EXISTS idx_devices_status ON devices (status, last_seen_at);

CREATE TABLE IF NOT EXISTS readings (
  id                TEXT PRIMARY KEY,
  device_id         TEXT NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
  ts                TIMESTAMPTZ NOT NULL,
  ts_source         TEXT NOT NULL DEFAULT 'server',
  pv_w              DOUBLE PRECISION NOT NULL DEFAULT 0,
  load_w            DOUBLE PRECISION NOT NULL DEFAULT 0,
  batt_w            DOUBLE PRECISION NOT NULL DEFAULT 0,
  soc               DOUBLE PRECISION NOT NULL DEFAULT 50,
  grid_w            DOUBLE PRECISION NOT NULL DEFAULT 0,
  grid_v            DOUBLE PRECISION NOT NULL DEFAULT 0,
  bat_v             DOUBLE PRECISION NOT NULL DEFAULT 0,
  temp_c            DOUBLE PRECISION NOT NULL DEFAULT 28,
  fault             INTEGER NOT NULL DEFAULT 0,
  warning           INTEGER NOT NULL DEFAULT 0,
  pv_wh             DOUBLE PRECISION NOT NULL DEFAULT 0,
  load_wh           DOUBLE PRECISION NOT NULL DEFAULT 0,
  batt_charge_wh    DOUBLE PRECISION NOT NULL DEFAULT 0,
  batt_discharge_wh DOUBLE PRECISION NOT NULL DEFAULT 0,
  grid_import_wh    DOUBLE PRECISION NOT NULL DEFAULT 0,
  grid_export_wh    DOUBLE PRECISION NOT NULL DEFAULT 0,
  data              JSONB NOT NULL DEFAULT '{}'::jsonb,
  created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
  CONSTRAINT uq_readings_device_ts UNIQUE (device_id, ts)
);
CREATE INDEX IF NOT EXISTS idx_readings_device_ts ON readings (device_id, ts DESC);
CREATE INDEX IF NOT EXISTS idx_readings_ts ON readings (ts DESC);

CREATE TABLE IF NOT EXISTS daily_energy (
  device_id          TEXT NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
  day                DATE NOT NULL,
  pv_kwh             DOUBLE PRECISION NOT NULL DEFAULT 0,
  load_kwh           DOUBLE PRECISION NOT NULL DEFAULT 0,
  batt_charge_kwh    DOUBLE PRECISION NOT NULL DEFAULT 0,
  batt_discharge_kwh DOUBLE PRECISION NOT NULL DEFAULT 0,
  grid_import_kwh    DOUBLE PRECISION NOT NULL DEFAULT 0,
  grid_export_kwh    DOUBLE PRECISION NOT NULL DEFAULT 0,
  updated_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (device_id, day)
);
CREATE INDEX IF NOT EXISTS idx_daily_device_day ON daily_energy (device_id, day DESC);

CREATE TABLE IF NOT EXISTS device_settings (
  device_id TEXT PRIMARY KEY REFERENCES devices(id) ON DELETE CASCADE,
  values    JSONB NOT NULL DEFAULT '{}'::jsonb,  -- nilai terlapor dari inverter
  desired   JSONB NOT NULL DEFAULT '{}'::jsonb,  -- keinginan UI yang belum ack
  synced_at TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS commands (
  id         TEXT PRIMARY KEY,
  device_id  TEXT NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
  reg        INTEGER NOT NULL,
  value      INTEGER NOT NULL,
  label      TEXT NOT NULL DEFAULT '',
  key        TEXT NOT NULL DEFAULT '',
  status     TEXT NOT NULL DEFAULT 'pending'
             CHECK (status IN ('pending', 'sent', 'ack_ok', 'ack_fail', 'expired')),
  detail     TEXT NOT NULL DEFAULT '',
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  sent_at    TIMESTAMPTZ,
  result_at  TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_commands_device_created ON commands (device_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_commands_pending ON commands (device_id, status) WHERE status IN ('pending', 'sent');

CREATE TABLE IF NOT EXISTS alerts (
  id         TEXT PRIMARY KEY,
  device_id  TEXT NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
  type       TEXT NOT NULL,
  severity   TEXT NOT NULL CHECK (severity IN ('info', 'warning', 'critical')),
  message    TEXT NOT NULL,
  ts         TIMESTAMPTZ NOT NULL DEFAULT now(),
  read_at    TIMESTAMPTZ,
  delivered  BOOLEAN NOT NULL DEFAULT FALSE
);
CREATE INDEX IF NOT EXISTS idx_alerts_device_ts ON alerts (device_id, ts DESC);
CREATE INDEX IF NOT EXISTS idx_alerts_unread ON alerts (read_at) WHERE read_at IS NULL;

CREATE TABLE IF NOT EXISTS audit_logs (
  id        TEXT PRIMARY KEY,
  user_id   TEXT,
  actor     TEXT NOT NULL DEFAULT '',
  action    TEXT NOT NULL,
  target    TEXT NOT NULL DEFAULT '',
  old_value TEXT NOT NULL DEFAULT '',
  new_value TEXT NOT NULL DEFAULT '',
  detail    TEXT NOT NULL DEFAULT '',
  ts        TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_audit_ts ON audit_logs (ts DESC);

CREATE TABLE IF NOT EXISTS ingest_dedupe (
  device_id  TEXT NOT NULL,
  payload_id TEXT NOT NULL,
  ts         TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (device_id, payload_id)
);
CREATE INDEX IF NOT EXISTS idx_ingest_dedupe_ts ON ingest_dedupe (ts);

CREATE TABLE IF NOT EXISTS app_settings (
  key   TEXT PRIMARY KEY,
  value JSONB NOT NULL
);
