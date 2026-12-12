-- Sensor suhu/kelembaban ruangan (DHT22 di ESP32 gateway).
-- Nilai nullable: perangkat tanpa sensor mengirim NULL.

ALTER TABLE readings
  ADD COLUMN IF NOT EXISTS room_temp_c DOUBLE PRECISION,
  ADD COLUMN IF NOT EXISTS room_humidity DOUBLE PRECISION;

ALTER TABLE readings_hourly
  ADD COLUMN IF NOT EXISTS room_temp_avg DOUBLE PRECISION,
  ADD COLUMN IF NOT EXISTS room_humidity_avg DOUBLE PRECISION;
