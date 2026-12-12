# Skema Profil Inverter

Profil mendeskripsikan cara membaca dan menulis register Modbus inverter. Server
memakai profil untuk men-decode payload mentah; firmware memakai blok baca yang sama
untuk mengambil register. Profil disimpan sebagai JSONB di PostgreSQL dan disajikan
ke firmware lewat `/api/device/config`.

## Kerangka

```json
{
  "key": "vendor-model",
  "vendor": "Vendor",
  "model": "Model",
  "protocol": "modbus-rtu",
  "baudrate": 9600,
  "parity": "none",
  "stopBits": 1,
  "ratedW": 5000,
  "description": "Deskripsi singkat.",
  "notes": "Catatan opsional.",
  "tags": ["hybrid", "off-grid"],

  "read": {
    "slaveDefault": 1,
    "gapMs": 300,
    "timeoutMs": 700,
    "blocks": [
      { "fc": 4, "start": 0, "count": 45, "target": "input" },
      { "fc": 4, "start": 45, "count": 45, "target": "input" },
      { "fc": 3, "start": 0, "count": 45, "target": "holding" }
    ]
  },

  "decoder": {
    "wordOrder": "big",
    "input": [
      { "i": 3, "k": "pv_w", "t": "u32", "s": 1 },
      { "i": 17, "k": "bat_v", "t": "u16", "s": 0.01 }
    ],
    "holding": [
      { "i": 34, "k": "charge_current", "t": "u16" }
    ]
  },

  "canonical": {
    "pv_w": { "field": "pv_w", "min": 0 },
    "load_w": { "field": "load_w", "min": 0 },
    "batt_w": { "field": "batt_w" },
    "soc": { "field": "soc", "min": 0, "max": 100, "int": true }
  },

  "writable": [
    {
      "id": "charge_current",
      "label": "Batas arus charge",
      "reg": 34,
      "type": "number",
      "min": 10,
      "max": 80,
      "step": 1
    }
  ],

  "metrics": [
    { "name": "Daya PV", "register": "input:3", "unit": "W", "access": "r" }
  ]
}
```

## Aturan penting

- `key` harus unik, huruf kecil/angka/titik/dash (2–64 karakter).
- `read.blocks` menentukan register yang dibaca firmware. `target`:
  - `input` → isi `input_raw`, indeks absolut
  - `holding` → isi `holding_raw`
  - `both` → baca sekali, salin ke kedua array (dipakai Deye yang satu blok holding)
- Bila `read.blocks` kosong, server menurunkan blok dari decoder (FC04 untuk input,
  FC03 untuk holding, mulai 0).
- `fc` 3 = holding, 4 = input. Maksimum 125 register per blok.
- `inputSize`/`holdingSize` dihitung otomatis dari blok & decoder. Firmware memakai
  nilai ini untuk array dengan indeks absolut.

## Decoder

Setiap entri: `{ "i": index, "k": nama_field, "t": tipe, "s": scale, "o": offset }`.

Rumus nilai: **physical = raw × s + o** (default `s=1`, `o=0`).

| Tipe | Lebar | Keterangan |
|------|-------|------------|
| `u16` | 1 | unsigned 16-bit |
| `s16` | 1 | signed 16-bit (two's complement) |
| `u32` | 2 | unsigned 32-bit, high word dulu |
| `s32` | 2 | signed 32-bit |
| `u32r` | 2 | unsigned 32-bit, low word dulu |
| `s32r` | 2 | signed 32-bit, low word dulu |
| `f32` | 2 | IEEE-754 float32, high word dulu |
| `f32r` | 2 | IEEE-754 float32, low word dulu |

`decoder.wordOrder = "little"` membalik urutan kata default untuk tipe 32-bit.
Indeks `i` menunjuk register pertama; tipe 2-kata memakai `i` dan `i+1`.

Nilai holding yang di-decode juga masuk ke peta field sehingga bisa dipakai canonical
dan ditampilkan sebagai setting.

## Canonical

Canonical memetakan field decoder menjadi metrik standar yang disimpan sebagai kolom
`readings` dan dipakai UI/alarm:

| Key | Arti |
|-----|------|
| `pv_w` | daya PV (W, ≥0) |
| `load_w` | daya beban (W, ≥0) |
| `batt_w` | daya baterai (W, + discharge / − charge) |
| `soc` | state of charge (%) |
| `grid_w` | daya grid (W, + impor / − ekspor) |
| `grid_v` | tegangan grid (V) |
| `bat_v` | tegangan baterai (V) |
| `temp_c` | suhu inverter (°C) |
| `fault` | kode fault |
| `warning` | kode warning |

Aturan: `{ "field": "nama" }` atau `{ "fields": ["a","b"], "scale": -1 }` untuk
kombinasi (mis. `batt_w = pv_w - load_w`). Opsi: `scale`, `offset`, `default`,
`min`, `max`, `int`.

Bila `canonical` tidak mendefinisikan sebuah key, decoder field dengan nama sama
dipakai otomatis. `soc` default 50 dan `temp_c` default 28 agar UI tetap aman.

## Writable (setting)

```json
{
  "id": "output_source",
  "label": "Sumber output",
  "reg": 1,
  "type": "options",
  "options": ["Utility", "Solar", "Battery"],
  "danger": false,
  "hint": "Pilih prioritas sumber daya."
}
```

`type`:

- `bool` — nilai `true/false`, ditulis 1/0.
- `number` — angka fisik. `min`/`max` dalam satuan fisik, `scale` untuk register
  berskala: nilai UI = raw × scale; nilai tulis = UI / scale.
- `time` — angka register (mis. menit sejak 00:00).
- `options` — pilihan berdasarkan indeks array; UI menampilkan label, server menulis
  indeks.
- `choices` — pilihan label→nilai eksplisit `[{ "label": "...", "value": 2 }]`.
- `flags` — bitfield dengan `flags: [{ "key": "...", "label": "...", "bit": 2 }]`.

`danger: true` mewajibkan `confirmDanger: true` di API dan memunculkan konfirmasi di
UI. Sertakan `dangerNote` untuk menjelaskan risikonya.

## Contoh: Growatt SPF

```json
"read": { "blocks": [
  { "fc": 4, "start": 0, "count": 45, "target": "input" },
  { "fc": 4, "start": 45, "count": 45, "target": "input" },
  { "fc": 3, "start": 0, "count": 45, "target": "holding" }
]},
"decoder": { "input": [
  { "i": 3, "k": "pv_w", "t": "u32", "s": 1 },
  { "i": 17, "k": "bat_v", "t": "u16", "s": 0.01 },
  { "i": 18, "k": "soc", "t": "u16" },
  { "i": 77, "k": "batt_w", "t": "s32" }
]}
```

## Contoh: Deye SUN-OG03LP1

Deye memakai satu blok holding 0..279 untuk telemetri. Profil membacanya sebagai
`both` sehingga array input dan holding sama-sama berisi indeks absolut:

```json
"read": { "blocks": [
  { "fc": 3, "start": 0, "count": 280, "target": "both" }
]},
"detect": { "source": "holding", "index": 0, "equals": 768 }
```

`decoder.input` dan `decoder.holding` memakai indeks absolut yang sama.

## Tips membuat profil baru

1. Cari register map resmi inverter (kolom alamat, tipe, skala, satuan).
2. Tentukan blok baca (gabungkan register berdekatan; maks 125).
3. Isi decoder untuk field yang dibutuhkan.
4. Petakan canonical; pastikan konvensi tanda daya baterai/grid.
5. Tambahkan writable hanya untuk register yang aman ditulis.
6. Uji dengan simulator atau gateway, cek `readings.data` di UI (tab Info).
7. Impor lewat UI; profil kustom tidak akan tertimpa saat server restart.
