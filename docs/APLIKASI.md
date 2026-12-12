# InverterHub — Dokumen Aplikasi & Fitur

Dokumen ini merangkum aplikasi yang berjalan saat ini: tujuan, arsitektur,
daftar fitur, alamat deployment, operasional, dan batasan yang masih ada.

Terakhir diperbarui: 11 Desember 2026.

---

## 1. Ringkasan

**InverterHub** adalah aplikasi monitoring inverter surya multi-merk. Gateway
**ESP32 + MAX485** membaca register Modbus RTU dari inverter, mengirim telemetri
ke server, dan dashboard menampilkan daya, energi harian, pengaturan, alarm,
serta status gateway secara realtime.

Dukungan inverter bersifat **berbasis profil JSON**, bukan kode. Menambah merk
atau model baru cukup dengan mengimpor profil register lewat UI — server dan
firmware tidak perlu diubah.

Stack:

| Lapisan | Teknologi |
|---------|-----------|
| Database | PostgreSQL 16 (JSONB untuk profil & data mentah) |
| Backend | Go 1.23, `net/http`, pgx v5, SSE |
| Frontend | Svelte 5 + Vite 6, TypeScript, UI gelap, bahasa Indonesia |
| Gateway | ESP32 + MAX485, firmware MicroPython |
| Deployment | Docker Compose (Postgres + Go API + Caddy static web) |

---

## 2. Status deployment

| Lingkungan | Alamat | Keterangan |
|------------|--------|------------|
| **Produksi** | `http://10.10.66.20:8080` | Docker Compose di `/opt/inverterhub`, host Debian 13 (Proxmox) |
| Staging | `http://10.10.66.10:8090` | Stack terpisah, tidak mengganggu layanan lain di server |

Akun admin produksi:

- Email: `admin@inverterhub.local`
- Password: tersimpan di server pada `/root/inverterhub-credentials.txt`
  (mode `600`), dibuat acak saat instalasi.
- Ganti password lewat menu **Pengaturan → Ubah password** setelah login pertama.

> Catatan: akses masih HTTP biasa. Untuk pemakaian jangka panjang sebaiknya
> dipasang HTTPS (Caddy reverse proxy / sertifikat internal) lalu set
> `COOKIE_SECURE=true` dan `PUBLIC_URL=https://...`.

---

## 3. Arsitektur alur data

```text
Inverter (Modbus RTU)
        │ RS485 A/B + GND
        ▼
ESP32 + MAX485
        │ WiFi / HTTP  (GET /api/device/config, POST /api/ingest)
        ▼
Go API :8080
  ├─ autentikasi token device (X-Device-Token)
  ├─ decode register memakai profil
  ├─ simpan reading + integrasi energi kWh harian
  ├─ evaluasi alarm
  ├─ antrean perintah tulis register
  └─ publikasi SSE ke browser
        │
        ▼
PostgreSQL 16  ◀── Caddy / SPA Svelte (browser)
```

- Firmware mengambil definisi blok baca, decoder, dan parameter UART dari
  `GET /api/device/config`, jadi satu firmware yang sama dapat dipakai untuk
  semua profil.
- Hasil pembacaan dikirim sebagai array register mentah dengan **indeks absolut**
  (`input_raw`, `holding_raw`). Server yang men-decode sesuai profil.
- Perintah tulis register diantrekan server; firmware menulis, membaca ulang
  (read-back), lalu melaporkan `cmd_results` pada siklus berikutnya.

---

## 4. Fitur yang tersedia saat ini

### 4.1 Login & sesi

- Login email + password, password di-hash **bcrypt**.
- Sesi disimpan di database, cookie **HttpOnly** `ih_session`.
- Satu sesi aktif per user; login baru menggugurkan sesi lama.
- Rate limit login untuk mencegah brute force.
- Logout dan ubah password dari UI.
- Akun admin pertama dibuat otomatis dari `ADMIN_EMAIL` / `ADMIN_PASSWORD`
  saat tabel user masih kosong.

### 4.2 Dashboard (`/#/`)

- Kartu total PV, beban, baterai (SOC + charge/discharge), grid (impor/ekspor).
- **Card “Aliran energi langsung”** — diagram PLTS → inverter → baterai/beban/PLN
  dengan garis putus-putus tegak siku beranimasi mengikuti arah aliran aktual
  (charge, discharge, impor, ekspor) dan status langsung/menunggu data.
- Neraca energi hari ini, kesehatan sistem, alarm terbaru, daftar perangkat.
- Diperbarui otomatis saat ada data baru (SSE + refresh berkala).

### 4.3 Perangkat (`/#/devices`)

- Daftar semua inverter dengan status online/offline dan telemetri terakhir.
- Pencarian berdasarkan nama, serial, lokasi, vendor, atau model.
- Tambah perangkat: pilih profil, isi nama/serial/lokasi/timezone/interval
  polling/kapasitas.
- Token gateway (`ih_...`) ditampilkan **sekali** saat perangkat dibuat, dengan
  tombol salin.
- Buka detail perangkat dari kartu.

### 4.4 Detail perangkat (`/#/devices/{id}`)

Enam tab:

1. **Ringkasan** — PV, beban, baterai, grid, telemetri terkini (tegangan
   baterai/grid, suhu, SOC), energi hari ini, alarm perangkat, info profil,
   statistik 24 jam.
2. **Grafik** — deret waktu 24 jam / 7 hari / 30 hari / 1 tahun / rentang kustom
   (resolusi otomatis: mentah ≤7 hari, per jam ≤400 hari, harian selebihnya):
   - daya PV, beban, grid (W)
   - daya baterai (positif = discharge, negatif = charge)
   - SOC & suhu
   - grafik batang energi harian
3. **Energi** — total 30 hari (PV, beban, impor, ekspor), grafik harian, dan
   tabel rinci per tanggal (PV, beban, charge, discharge, impor, ekspor).
4. **Pengaturan** — daftar register yang dapat ditulis beserta nilai saat ini:
   - tipe `number` dengan min/max/step/skala,
   - `bool` (switch),
   - `options` / `choices` (dropdown),
   - `time` (input jam),
   - `flags` (checkbox per bit).
   Nilai berisiko wajib konfirmasi (`danger`), lalu dikirim ke antrean command.
   UI memberi popup bertahap: “menunggu konfirmasi gateway” saat dikirim, popup
   **Berhasil** hanya setelah ack read-back diterima, popup **Gagal** bila
   gateway melaporkan gagal/kedaluwarsa. Tombol Terapkan terkunci selama
   perintah setting yang sama masih menunggu ack.
5. **Perintah** — 50 perintah terakhir: waktu, setting, register, nilai, status
   (`pending`, `sent`, `ack_ok`, `ack_fail`, `expired`), dan detail read-back.
6. **Info** — token gateway (tampilkan/salin/regenerasi), data perangkat,
   edit perangkat, zona berbahaya (hapus perangkat + seluruh datanya), profil
   register & daftar blok baca, serta field mentah hasil decode terakhir.

Edit perangkat mencakup nama, serial, lokasi, zona waktu, interval polling, dan
kapasitas (W). Hapus perangkat membutuhkan pengetikan nama sebagai konfirmasi.

### 4.5 Profil inverter (`/#/profiles`)

- Tiga profil bawaan yang ditanam di binary Go:
  - `growatt-spf-5000-es` — Growatt SPF 5000 ES
  - `growatt-spf-6000-plus` — Growatt SPF 6000 Plus
  - `deye-sun-og03lp1` — Deye SUN-OG03LP1 3,6–6,6 kW
- Pencarian profil berdasarkan vendor/model/tag.
- Lihat detail dokumen JSON dan **salin JSON**.
- **Impor profil kustom** dari teks JSON (validasi skema + decoder).
- Hapus profil kustom; profil bawaan tidak dapat ditimpa atau dihapus.
- Sinkronisasi profil bawaan saat server start; profil kustom dengan key sama
  tidak tertimpa.

Skema lengkap: [`PROFILES.md`](PROFILES.md).

### 4.6 Alarm (`/#/alerts`)

- Daftar alarm gabungan semua perangkat.
- Filter “semua” / “belum dibaca”.
- Tandai satu alarm atau semua alarm sebagai dibaca.
- Badge jumlah alarm belum dibaca di topbar/sidebar.
- Jenis alarm saat ini:
  - fault & warning dari inverter,
  - SOC baterai rendah,
  - suhu inverter tinggi,
  - overload (beban melebihi kapasitas),
  - gateway offline melewati ambang (`OFFLINE_AFTER_TICKS`).
- Alarm baru dikirim realtime lewat SSE dan didedupe agar tidak spam.

### 4.7 Pengaturan (`/#/settings`)

- Info akun (nama, email, role).
- Ubah password (verifikasi password lama, minimal 8 karakter).
- Status server: versi, status database, uptime, jumlah koneksi SSE.
- Penyimpanan data: retensi, jumlah/ukuran `readings`, ukuran database, data tertua.
- Tentang aplikasi dan pintasan navigasi.

### 4.8 Realtime (SSE)

- Endpoint `GET /api/events` mengirim event `reading` dan `alert`.
- Topbar menampilkan indikator **Realtime** dan status koneksi.
- Browser otomatis reconnect; server mengirim heartbeat `: ping` tiap 25 detik.
- Halaman detail perangkat ikut memperbarui telemetri dan alarm tanpa reload.

### 4.9 Gateway ESP32 + MAX485

Firmware: [`../firmware/esp32/main.py`](../firmware/esp32/main.py).

- **Mode hardcode (aktif saat ini):** `WIFI_SSID`, `WIFI_PASS`, `SERVER_URL`,
  dan `DEVICE_TOKEN` diisi langsung di blok `EDIT DI SINI` pada `main.py`.
  Portal provisioning dinonaktifkan (`USE_PORTAL = False`) sehingga ESP32
  langsung konek tanpa AP/config.json.
- Portal WiFi captive masih tersedia bila `USE_PORTAL = True` (pertama boot /
  tombol BOOT ditahan 3 detik), lalu konfigurasi disimpan di `config.json`.
- Sinkronisasi NTP, fetch profil & blok baca dari server.
- Interval polling default **3 detik** (minimum server 2 detik), dapat diubah
  per perangkat lewat UI. Nilai dari server selalu menimpa default firmware.
- Dukungan FC03 (holding), FC04 (input), target `input`/`holding`/`both`.
- Penulisan register + read-back verification untuk perintah dari server.
- Buffer offline kecil: payload disimpan saat koneksi putus lalu dikirim ulang.
- Mode `SELFTEST` untuk uji kabel RS485 tanpa WiFi.
- Satu firmware universal untuk semua profil.
- **Sensor ruangan DHT22 (opsional)** — suhu + kelembaban ruangan dibaca dari
  GPIO27 (min. 2 detik antar baca, nilai di luar rentang diabaikan server),
  dikirim sebagai `room_temp_c`/`room_humidity`, tampil di detail perangkat
  (telemetri + grafik) dan kartu perangkat. Set `USE_DHT22 = False` bila
  sensor tidak dipasang; wiring DHT22 ada di header `main.py`.
- **Info jaringan gateway** — SSID WiFi + IP ESP32 dikirim jarang (hanya saat
  pertama terhubung/berubah, lalu tiap 5 menit), disimpan sebagai nilai
  terakhir per perangkat (bukan riwayat), dan tampil di kartu perangkat serta
  detail perangkat.

Konfigurasi yang terpasang di source saat ini: `SERVER_URL =
http://10.10.66.20:8080` dan `DEVICE_TOKEN` milik perangkat **Inverter Utama**.
`WIFI_SSID` dan `WIFI_PASS` masih berupa placeholder (`GANTI_...`) dan **wajib
diisi sebelum firmware di-flash**, karena portal tidak lagi dipakai.

### 4.10 Simulator gateway

[`../tools/simulator.py`](../tools/simulator.py) membangun register mentah
sesuai profil dan mengirim ke `/api/ingest`, sehingga UI dan API bisa diuji
tanpa hardware.

```bash
python3 tools/simulator.py --url http://10.10.66.20:8080 \
  --token ih_xxx --interval 10
# mode payload legacy (tanpa register):
python3 tools/simulator.py --url http://10.10.66.20:8080 --token ih_xxx --legacy
```

Saat ini ada perangkat contoh **“Simulator Growatt”** di kedua server hasil uji
simulator. Perangkat ini boleh dihapus dari tab **Info → Hapus perangkat** bila
tidak diperlukan.

### 4.11 API

Kontrak lengkap ada di [`API.md`](API.md). Ringkasnya:

- Publik: `GET /api/health`, `POST /api/auth/login`, `POST /api/ingest`,
  `GET /api/device/config`.
- Sesi: `GET /api/auth/me`, `POST /api/auth/logout`,
  `POST /api/auth/password`, `GET /api/events`.
- Profil: `GET/POST /api/profiles`, `GET/DELETE /api/profiles/{key}`.
- Perangkat: CRUD, dashboard, readings (bucket `raw` s/d `1d`), energi harian,
  settings, commands, token reveal/regenerate.
- Alarm: daftar, tandai satu, tandai semua.

### 4.12 Keamanan & ketahanan

- Password bcrypt; sesi database; cookie HttpOnly + SameSite.
- Token device berprefix `ih_`, disimpan terenkripsi **AES-GCM** (kunci dari
  `APP_SECRET`) dan hanya hint 4 karakter yang ditampilkan di UI.
- Regenerasi token memutus gateway lama sampai firmware diperbarui.
- Rate limit ingest dan login (in-memory per proses).
- Validasi ukuran body (maks 2 MB), `DisallowUnknownFields`, validasi profil.
- Ingest idempoten lewat `payload_id`; retry gateway tidak menggandakan data,
  tetapi hasil command tetap diproses.
- Migrasi database otomatis saat server start; retry koneksi DB untuk
  docker-compose.
- Job pembersihan berkala: sesi kedaluwarsa, command kedaluwarsa, dedupe.
- Semua timestamp disimpan UTC; tanggal energi mengikuti zona waktu perangkat.
- Audit log untuk aksi sensitif (login, token, perubahan perangkat, dsb).

### 4.13 Energi harian

- Integrasi daya (trapezoid) dari reading berurutan → Wh, di-upsert ke tabel
  `daily_energy` per perangkat per tanggal lokal.
- Kolom: PV, beban, charge baterai, discharge baterai, impor grid, ekspor grid.
- Konvensi tanda: `batt_w` positif = discharge; `grid_w` positif = impor.
- Reading yang datang tidak berurutan (buffer offline lama) tidak merusak
  integrasi energi.

### 4.14 Retensi data & penghematan penyimpanan

Data mentah di `readings` tumbuh cepat pada interval 3 detik (±28.800 baris/hari
per perangkat). Sistem menyimpannya dalam **tiga lapis** supaya data 1 tahun
tetap bisa dibuka tanpa membebani server:

| Lapis | Isi | Disimpan |
|-------|-----|----------|
| Mentah (`readings`) | tiap 3 detik | `READING_RETENTION_DAYS` (default **7 hari**) |
| Per jam (`readings_hourly`) | rata-rata, max, min, kWh per jam | `HOURLY_RETENTION_DAYS` (default **400 hari**) |
| Harian (`daily_energy`) | total kWh, puncak, SOC per hari | selamanya |

- Ringkasan per jam dibuat otomatis tiap 10 menit dari data mentah; hari yang
  selesai difinalisasi ulang hitung totalnya.
- Retensi berjalan sekali sehari **setelah backfill ringkasan dipastikan
  berhasil**; bila backfill gagal, data mentah tidak dihapus. Penghapusan
  bertahap per batch 5.000 baris. `0` = nonaktif.
- Grafik detail perangkat: 24 jam, 7 hari, 30 hari, **1 tahun**, dan rentang
  kustom. Resolusi otomatis: ≤7 hari data mentah, ≤400 hari per jam, lebih
  lama harian.
- Ukuran stabil perkiraan: ±0,5 GB mentah (7 hari) + beberapa MB per jam/harian,
  jauh lebih kecil dari 30 hari mentah penuh (±1,5–2,7 GB).

### 4.15 Perbandingan (`/#/compare`)

- Menu **Perbandingan** mengadu dua sisi dari tabel harian (cepat, puluhan baris):
  - **Waktu berbeda** — perangkat sama, mis. Desember vs April.
  - **Perangkat berbeda** — dua inverter pada periode yang sama.
- Metrik: total PV/beban/charge/discharge/impor/ekspor (kWh), PV & beban puncak,
  SOC rata-rata, suhu maksimum, PV per kW terpasang, cakupan data, dan — bila
  tarif diisi — biaya impor, nilai ekspor, biaya bersih, estimasi hemat (Rupiah).
- Grafik batang per tanggal (mode waktu: dipasangkan urut tanggal 1, 2, …) dan
  ekspor CSV.
- Tarif diisi per perangkat: **Tarif listrik (Rp/kWh)** dan **Tarif ekspor
  (Rp/kWh)** pada form tambah/ubah perangkat. Rumus hemat =
  (beban × tarif) − (impor × tarif − ekspor × tarif ekspor).

---

## 5. Data & struktur proyek

Tabel utama PostgreSQL:

| Tabel | Isi |
|-------|-----|
| `users`, `sessions` | akun & sesi login |
| `profiles` | dokumen profil JSONB (bawaan/kustom) |
| `devices` | perangkat, token terenkripsi, konfigurasi alarm |
| `readings` | telemetri + data mentah hasil decode (JSONB) |
| `daily_energy` | agregat kWh harian per perangkat |
| `alerts` | alarm & status baca |
| `commands` | antrean/perintah tulis register & hasil ack |
| `device_settings` | nilai setting terakhir + nilai `desired` |
| `ingest_dedupe` | idempotensi payload gateway |
| `audit_log` | jejak aksi sensitif |

Struktur folder:

```text
inverterhub/
├── server/              Go API (cmd, api, ingest, profile, store, events, httpx)
├── web/                 Svelte 5 + Vite (pages, components, lib)
├── firmware/esp32/      firmware MicroPython universal
├── tools/               simulator gateway
├── docs/                API.md, PROFILES.md, APLIKASI.md
├── docker-compose.yml   db + server + web (Caddy)
├── Caddyfile            di dalam web/
├── .env.example
├── Makefile
└── README.md
```

---

## 6. Operasional

### Perintah Docker (di server)

```bash
cd /opt/inverterhub
docker compose ps                 # status container
docker compose logs -f server     # log API
docker compose logs -f web        # log Caddy
docker compose restart server
docker compose down               # stop (data tetap di volume)
docker compose up -d --build      # deploy ulang setelah update
```

### Backup database

```bash
cd /opt/inverterhub
docker compose exec -T db pg_dump -U inverterhub inverterhub \
  | gzip > /root/inverterhub-$(date +%F).sql.gz
```

Volume data: `inverterhub_pgdata`.

### Update aplikasi

Dari mesin pengembangan:

```bash
cd /home/takathena/Projects/inverterhub
tar -czf - --exclude=node_modules --exclude=dist --exclude=.git --exclude=.env . \
  | ssh root@10.10.66.20 'tar -xzf - -C /opt/inverterhub'
ssh root@10.10.66.20 'cd /opt/inverterhub && docker compose up -d --build'
```

### Konfigurasi penting (`.env`)

| Variabel | Fungsi |
|----------|--------|
| `APP_SECRET` | kunci enkripsi token device (jangan diganti sembarangan) |
| `ADMIN_EMAIL`, `ADMIN_PASSWORD` | akun awal saat database masih kosong |
| `POSTGRES_*` | kredensial database internal |
| `WEB_PORT` | port publik Caddy (sekarang `8080`) |
| `PUBLIC_URL` | URL publik untuk log/tautan |
| `COOKIE_SECURE` | `true` bila sudah HTTPS |
| `OFFLINE_AFTER_TICKS` | jumlah interval tanpa data sebelum status offline |
| `READING_RETENTION_DAYS` | umur maksimum data mentah `readings` (hari), `0` = selamanya |
| `HOURLY_RETENTION_DAYS` | umur maksimum ringkasan per jam (hari), default 400 |
| `INGEST_RATE_PER_MIN`, `LOGIN_RATE_PER_MIN` | rate limit |
| `DISABLE_JOBS` | matikan job latar untuk debugging |

---

## 7. Batasan & catatan saat ini

- **Belum ada HTTPS** di deployment saat ini; gunakan reverse proxy/TLS untuk
  produksi.
- **Manajemen user belum ada di UI** — role `admin`/`user` sudah ada di skema
  dan API, tetapi belum ada halaman tambah/edit user. Saat ini satu akun admin.
- **Retensi data readings belum otomatis** — tabel `readings` tumbuh terus;
  perlu strategi partisi/retensi bila volume besar.
- **Belum ada notifikasi eksternal** (email/Telegram/WebPush); alarm hanya di UI.
- **Belum ada ekspor CSV/PDF** untuk laporan energi.
- **Dukungan inverter terbatas pada profil** — register map harus sesuai dokumen
  vendor; profil kustom perlu diuji dengan perangkat nyata.
- **Satu gateway = satu perangkat**; belum ada konsep banyak inverter per gateway.
- **Belum ada audit log viewer di UI**; data audit tersimpan di database.
- Simulator hanya untuk pengujian; jangan dipakai sebagai pengganti verifikasi
  hardware.

---

## 8. Referensi

- [`../README.md`](../README.md) — mulai cepat, arsitektur, hardware.
- [`API.md`](API.md) — endpoint, kontrak ingest, SSE, command.
- [`PROFILES.md`](PROFILES.md) — skema profil, decoder, canonical, writable.
- Firmware: [`../firmware/esp32/main.py`](../firmware/esp32/main.py)
- Simulator: [`../tools/simulator.py`](../tools/simulator.py)
