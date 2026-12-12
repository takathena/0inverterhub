-- Ringkasan per jam + tarif listrik per perangkat.
-- Data mentah (readings) hanya disimpan beberapa hari, sedangkan ringkasan
-- per jam disimpan lebih lama dan ringkasan harian (daily_energy) selamanya.

ALTER TABLE devices
  ADD COLUMN IF NOT EXISTS tariff_per_kwh DOUBLE PRECISION NOT NULL DEFAULT 0,
  ADD COLUMN IF NOT EXISTS export_tariff_per_kwh DOUBLE PRECISION NOT NULL DEFAULT 0;

ALTER TABLE daily_energy
  ADD COLUMN IF NOT EXISTS pv_peak_w DOUBLE PRECISION NOT NULL DEFAULT 0,
  ADD COLUMN IF NOT EXISTS load_peak_w DOUBLE PRECISION NOT NULL DEFAULT 0,
  ADD COLUMN IF NOT EXISTS soc_min DOUBLE PRECISION NOT NULL DEFAULT 100,
  ADD COLUMN IF NOT EXISTS soc_max DOUBLE PRECISION NOT NULL DEFAULT 0,
  ADD COLUMN IF NOT EXISTS temp_max_c DOUBLE PRECISION NOT NULL DEFAULT 0,
  ADD COLUMN IF NOT EXISTS samples BIGINT NOT NULL DEFAULT 0;

CREATE TABLE IF NOT EXISTS readings_hourly (
  device_id         TEXT NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
  hour              TIMESTAMPTZ NOT NULL,
  pv_avg_w          DOUBLE PRECISION NOT NULL DEFAULT 0,
  load_avg_w        DOUBLE PRECISION NOT NULL DEFAULT 0,
  batt_avg_w        DOUBLE PRECISION NOT NULL DEFAULT 0,
  soc_avg           DOUBLE PRECISION NOT NULL DEFAULT 0,
  grid_avg_w        DOUBLE PRECISION NOT NULL DEFAULT 0,
  pv_peak_w         DOUBLE PRECISION NOT NULL DEFAULT 0,
  load_peak_w       DOUBLE PRECISION NOT NULL DEFAULT 0,
  soc_min           DOUBLE PRECISION NOT NULL DEFAULT 100,
  soc_max           DOUBLE PRECISION NOT NULL DEFAULT 0,
  temp_max_c        DOUBLE PRECISION NOT NULL DEFAULT 0,
  pv_wh             DOUBLE PRECISION NOT NULL DEFAULT 0,
  load_wh           DOUBLE PRECISION NOT NULL DEFAULT 0,
  batt_charge_wh    DOUBLE PRECISION NOT NULL DEFAULT 0,
  batt_discharge_wh DOUBLE PRECISION NOT NULL DEFAULT 0,
  grid_import_wh    DOUBLE PRECISION NOT NULL DEFAULT 0,
  grid_export_wh    DOUBLE PRECISION NOT NULL DEFAULT 0,
  samples           BIGINT NOT NULL DEFAULT 0,
  updated_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (device_id, hour)
);
CREATE INDEX IF NOT EXISTS idx_readings_hourly_device_hour
  ON readings_hourly (device_id, hour DESC);
