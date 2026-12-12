-- Info konektivitas gateway terakhir yang dilaporkan ESP32:
-- SSID WiFi yang dipakai dan alamat IP yang diterima gateway.
ALTER TABLE devices
  ADD COLUMN IF NOT EXISTS wifi_ssid TEXT NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS device_ip TEXT NOT NULL DEFAULT '';
