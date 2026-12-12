# InverterHub

Monitoring inverter surya **multi-merk** dengan stack **PostgreSQL + Go + Svelte + Vite**.
Gateway **ESP32 + MAX485** membaca register Modbus RTU inverter, mengirim telemetri ke
server, dan dashboard menampilkan daya, energi harian, setting, serta alarm secara
realtime.

Profil inverter adalah **data JSON**, bukan kode. Menambah dukungan inverter baru tidak
memerlukan perubahan server maupun firmware — cukup impor profil lewat UI.

## Fitur

- **Multi-inverter & multi-merk**: Growatt SPF 5000/6000 ES Plus, Deye SUN-OG03LP1
  3,6–6,6 kW, dan inverter Modbus lain lewat profil kustom.
- **Gateway universal**: satu firmware MicroPython mengambil blok baca/tulis dari
  server (`GET /api/device/config`), mendukung FC03/FC04, target `input`/`holding`/`both`.
- **Realtime**: Server-Sent Events untuk reading dan alarm.
- **Energi harian**: integrasi daya (trapezoid) → kWh per hari, per perangkat.
- **Kontrol setting**: antrean perintah tulis register + read-back verification,
  konfirmasi untuk setting berisiko.
- **Alarm**: fault/warning inverter, SOC rendah, suhu tinggi, overload, dengan dedupe.
- **Keamanan**: password bcrypt, sesi database, cookie HttpOnly, token device
  di-hash + dienkripsi AES-GCM, rate limiting, audit log.
- **UI Indonesia** bertema gelap, responsif.

## Arsitektur

```
┌──────────────┐  RS485   ┌──────────────┐   WiFi/HTTP   ┌─────────────────────┐
│  Inverter    │─────────▶│ ESP32+MAX485 │──────────────▶│  Go API (:8080)     │
│  (Modbus RTU)│  A/B/GND │  firmware    │  X-Device-   │  ingest, decode,    │
└──────────────┘          └──────────────┘  Token       │  energi, perintah   │
                                                        └──────────┬──────────┘
                                                                   │ pgx
┌──────────────┐    HTTPS/HTTP     ┌──────────────┐          ┌─────▼──────────┐
│  Browser     │──────────────────▶│ Caddy / Vite │─────────▶│  PostgreSQL 16 │
│  Svelte SPA  │      /api/*       │   (web)      │          │  readings, dsb │
└──────────────┘                   └──────────────┘          └────────────────┘
```

## Mulai cepat (Docker)

```bash
cp .env.example .env
# WAJIB: isi APP_SECRET (openssl rand -hex 32) dan ADMIN_PASSWORD
docker compose up -d --build
```

Buka `http://localhost:8090`. Login memakai `ADMIN_EMAIL` / `ADMIN_PASSWORD`.
Password admin hanya dibuat saat tabel `users` masih kosong; jika `.env` diubah
setelah instalasi, password lama tetap berlaku (ganti lewat menu Pengaturan).

Perintah berguna:

```bash
make up        # build + start
make logs      # log
make down      # stop
make ps
```

## Pengembangan lokal

Prasyarat: Go 1.23+, Node 20+, PostgreSQL 16.

```bash
# 1. Database
createdb inverterhub
export DATABASE_URL='postgres://localhost/inverterhub?sslmode=disable'
export APP_SECRET="$(openssl rand -hex 32)"
export ADMIN_PASSWORD='ganti-dengan-password-admin'

# 2. API
cd server && go run ./cmd/inverterhub
# mendengarkan :8080, migrasi & profil bawaan otomatis

# 3. Frontend
cd web && npm install && npm run dev
# http://localhost:5173, /api diproxy ke :8080
```

Membuat perangkat: menu **Perangkat → Tambah perangkat**. Salin token `ih_...` yang
muncul ke blok `EDIT DI SINI` pada `firmware/esp32/main.py`.

## Gateway ESP32 + MAX485

Firmware: [`firmware/esp32/main.py`](firmware/esp32/main.py) (MicroPython).

| ESP32 | MAX485 |
|-------|--------|
| GPIO17 (TX) | DI |
| GPIO16 (RX) | RO |
| GPIO4 | DE + RE (disatukan) |
| GND | GND |
| — | A/B ke inverter (tukar bila timeout) |

1. Flash MicroPython ke ESP32.
2. Edit blok `EDIT DI SINI` di `main.py`:
   ```python
   WIFI_SSID = "NAMA_WIFI"
   WIFI_PASS = "PASSWORD_WIFI"
   SERVER_URL = "http://10.10.66.20:8080"
   DEVICE_TOKEN = "ih_..."
   USE_PORTAL = False
   ```
3. Upload `main.py` saja.
4. Portal provisioning **nonaktif sementara** (`USE_PORTAL = False`). ESP32
   langsung konek memakai nilai hardcode; tombol BOOT hanya menampilkan pesan.
   Set `USE_PORTAL = True` bila ingin memakai portal lagi.
5. Untuk tes kabel tanpa WiFi, set `SELFTEST = True` di firmware.

Firmware otomatis mengambil profil dari server, mendeteksi FC03/FC04, menulis setting,
dan menyimpan payload saat koneksi putus (buffer kecil) lalu mengirim ulang.
Interval polling default 3 detik (minimum 2 detik) dan mengikuti nilai
`pollIntervalSec` perangkat dari server.

## Simulator

Tanpa hardware, gunakan simulator yang membangun register mentah sesuai profil:

```bash
IH_TOKEN=ih_xxx python3 tools/simulator.py --url http://localhost:8090 --interval 10
# mode payload sederhana:
python3 tools/simulator.py --url http://localhost:8090 --token ih_xxx --legacy
```

## Menambah inverter baru

1. Buat JSON sesuai skema di [`docs/PROFILES.md`](docs/PROFILES.md).
2. Menu **Profil Inverter → Impor profil**, tempel JSON.
3. Buat perangkat baru dengan profil tersebut.
4. Selesai — firmware mengambil definisi blok baca secara otomatis.

Profil bawaan disinkronkan setiap server start dan **tidak pernah menimpa** profil
kustom dengan key yang sama.

## Struktur proyek

```
server/                 Go API
  cmd/inverterhub/      main
  internal/api/         handler HTTP, auth, SSE
  internal/ingest/      kontrak device, decode, energi, command
  internal/profile/     parser + decoder + profil bawaan (embed)
  internal/store/       pgx pool, migrasi, job kebersihan
  internal/events/      hub SSE
  internal/httpx/       helper JSON, rate limit
web/                    Svelte 5 + Vite
  src/pages/            Dashboard, Devices, DeviceDetail, Profiles, Alerts, Settings
  src/components/       Chart, BarChart, Modal, Sidebar, dll
firmware/esp32/         firmware MicroPython universal
tools/simulator.py      simulator gateway
docs/                   API & skema profil
```

## Dokumen

- [`docs/APLIKASI.md`](docs/APLIKASI.md) — ringkasan aplikasi, fitur saat ini,
  operasional, dan batasan.
- [`docs/API.md`](docs/API.md) — kontrak ingest, endpoint, SSE, antrean perintah.
- [`docs/PROFILES.md`](docs/PROFILES.md) — skema profil, decoder, canonical, writable.

## Catatan produksi

- Jalankan di belakang HTTPS; set `COOKIE_SECURE=true` dan `PUBLIC_URL=https://...`.
- `APP_SECRET` yang berubah membuat token device lama tidak bisa didekripsi
  (regenerasi token lewat UI). Jangan ganti tanpa alasan.
- Backup volume PostgreSQL (`pgdata`) secara berkala.
- `readings` tidak dihapus otomatis; tambahkan retensi/partisi bila volume besar.
