# API InverterHub

Base URL: `http://<server>:8090/api`. Semua request/response JSON (kecuali SSE).
Autentikasi dashboard memakai cookie sesi `ih_session` (HttpOnly). Endpoint device
memakai header `X-Device-Token: ih_...`.

## Publik

| Method | Path | Keterangan |
|--------|------|------------|
| `GET` | `/health` | Status server + database |
| `POST` | `/auth/login` | `{email, password}` → set cookie sesi |
| `POST` | `/ingest` | Kirim telemetri device (token) |
| `GET` | `/device/config` | Ambil profil & interval (token) |

## Sesi (cookie)

| Method | Path | Keterangan |
|--------|------|------------|
| `POST` | `/auth/logout` | Hapus sesi |
| `GET` | `/auth/me` | User aktif + jumlah alarm belum dibaca |
| `POST` | `/auth/password` | `{oldPassword, newPassword}` |
| `GET` | `/events` | SSE realtime |

## Profil

| Method | Path | Keterangan |
|--------|------|------------|
| `GET` | `/profiles` | Daftar ringkas profil |
| `GET` | `/profiles/{key}` | Dokumen JSON lengkap |
| `POST` | `/profiles` | Impor profil (admin) |
| `DELETE` | `/profiles/{key}` | Hapus profil kustom (admin) |

## Perangkat & dashboard

| Method | Path | Keterangan |
|--------|------|------------|
| `GET` | `/overview` | Agregat semua perangkat + alarm |
| `GET` | `/devices` | Daftar perangkat + reading terakhir |
| `POST` | `/devices` | Tambah perangkat → token sekali tampil |
| `GET` | `/devices/{id}` | Detail + reading terakhir |
| `PATCH` | `/devices/{id}` | Ubah nama/serial/lokasi/timezone/interval/ratedW/alertConfig |
| `DELETE` | `/devices/{id}` | Hapus perangkat + data |
| `GET` | `/devices/{id}/token` | Tampilkan token (audit) |
| `POST` | `/devices/{id}/token` | Regenerasi token |
| `GET` | `/devices/{id}/dashboard` | Semua data halaman detail |
| `GET` | `/devices/{id}/readings?hours=24&bucket=5m` | Time series (bucket: `raw`,`1m`,`5m`,`15m`,`1h`,`6h`,`1d`) |
| `GET` | `/devices/{id}/energy?days=30` | Energi harian |
| `GET` | `/devices/{id}/settings` | Nilai, desired, spesifikasi writable, antrean |
| `POST` | `/devices/{id}/settings` | `{key, value, confirmDanger}` → antrekan tulis |
| `GET` | `/devices/{id}/commands` | 50 perintah terakhir |
| `GET` | `/storage` | Statistik penyimpanan: retensi mentah/per jam, jumlah/ukuran readings & per jam, ukuran DB |
| `GET` | `/compare?aDevice=&aFrom=&aTo=&bDevice=&bFrom=&bTo=` | Perbandingan dua periode/perangkat dari agregat harian (+ estimasi Rp dari tarif perangkat) |
| `GET` | `/devices/{id}/series?from=&to=&res=auto|raw|hour|day` | Deret waktu rentang kustom, resolusi otomatis |

## Alarm

| Method | Path | Keterangan |
|--------|------|------------|
| `GET` | `/alerts?limit=50&unread=1&deviceId=...` | Daftar alarm |
| `POST` | `/alerts/{id}/read` | Tandai dibaca |
| `POST` | `/alerts/read-all` | Tandai semua |

---

## Kontrak device

### `POST /api/ingest`

Header:

```
X-Device-Token: ih_xxxxxxxxxxxxxxxx
Content-Type: application/json
```

Body (disarankan, berbasis register):

```json
{
  "payload_id": "a1b2c3-1700000000-000123",
  "profile_key": "growatt-spf-5000-es",
  "device_ts": 1700000000,
  "interval_sec": 30,
  "slave": 1,
  "ok": true,
  "input_raw": [0, 3600, 3600, 0, 1400, ...],
  "holding_raw": [1, 0, 0, ...],
  "error": null,
  "cmd_results": [
    { "id": "cmd_...", "ok": true, "readback": 60, "error": null }
  ]
}
```

- `input_raw` / `holding_raw` adalah array integer dengan **indeks absolut**.
  Nilai yang tidak dibutuhkan boleh `0`.
- `profile_key` opsional, hanya diagnostik; server tetap memakai profil yang
  tersimpan di database.
- `payload_id` membuat ingest idempoten (dedupe). Bila sudah pernah diterima,
  server membalas `200` dengan `duplicate: true` dan tetap mengirim antrean command.
- `device_ts` epoch detik (milidetik otomatis dikonversi). Ditolak bila menyimpang
  >24 jam dari waktu server; server memakai waktunya sendiri.
- `cmd_results` adalah hasil penulisan register dari siklus sebelumnya.

Body legacy (tanpa register; untuk simulator/uji):

```json
{ "pvW": 3200, "loadW": 900, "battW": -400, "soc": 68, "gridW": 0, "tempC": 36 }
```

Respons:

```json
{
  "ok": true,
  "readingId": "rd_...",
  "ts": "2026-02-11T03:04:05.000Z",
  "intervalSec": 30,
  "commands": [
    { "id": "cmd_...", "reg": 34, "value": 60, "label": "Batas arus charge", "key": "charge_current", "min": 10, "max": 80 }
  ]
}
```

Firmware menulis command, membaca ulang register, lalu mengirim `cmd_results` pada
POST berikutnya. Server menandai `ack_ok`/`ack_fail` dan menghapus `desired` bila ack.

Kode error umum: `401 invalid_token`, `422 no_readings`, `429 rate_limited`.

### `GET /api/device/config`

Mengembalikan profil aktif, parameter UART, dan interval:

```json
{
  "ok": true,
  "device": { "id": "dev_...", "name": "Rumah", "profileKey": "growatt-spf-5000-es", "intervalSec": 30, "timezone": "Asia/Jakarta" },
  "profile": {
    "key": "growatt-spf-5000-es",
    "baudrate": 9600,
    "read": { "blocks": [ { "fc": 4, "start": 0, "count": 45, "target": "input" } ] },
    "inputSize": 90,
    "holdingSize": 45,
    "writable": [ ... ]
  },
  "serverTime": 1700000000
}
```

Firmware wajib memakai `inputSize`/`holdingSize` untuk ukuran array.

---

## SSE

`GET /api/events` (cookie sesi) mengirim:

```
event: message
data: {"type":"reading","deviceId":"dev_...","reading":{"ts":"...","pvW":3200,...}}

event: message
data: {"type":"alert","deviceId":"dev_...","alert":{"id":"al_...","severity":"warning","message":"..."}}
```

Heartbeat berupa komentar `: ping` setiap 25 detik. Browser `EventSource` otomatis
reconnect.

## Konvensi daya

- `batt_w` positif = **discharge**, negatif = **charge**.
- `grid_w` positif = **impor**, negatif = **ekspor**.
- `pv_w`, `load_w` selalu ≥ 0.
- `soc` 0–100 (%).
