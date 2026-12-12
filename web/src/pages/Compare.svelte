<script lang="ts">
  import { onMount } from 'svelte'
  import BarChart from '../components/BarChart.svelte'
  import Icon from '../components/Icon.svelte'
  import { ApiError, api } from '../lib/api'
  import type { CompareResult, Device } from '../lib/types'
  import { fmtKwh, fmtNumber, fmtW } from '../lib/utils'

  type Metric = {
    label: string
    a: number
    b: number
    format: (v: number) => string
    lowerBetter?: boolean
  }

  let devices: Device[] = []
  let loading = true
  let busy = false
  let error = ''
  let mode: 'period' | 'device' = 'period'
  let aDevice = ''
  let bDevice = ''
  let aMonth = ''
  let bMonth = ''
  let result: CompareResult | null = null

  function monthKey(offset = 0): string {
    const d = new Date()
    d.setUTCDate(1)
    d.setUTCMonth(d.getUTCMonth() + offset)
    return `${d.getUTCFullYear()}-${String(d.getUTCMonth() + 1).padStart(2, '0')}`
  }

  function monthRange(m: string): { from: string; to: string } {
    const [y, mo] = m.split('-').map(Number)
    if (!y || !mo) return { from: '', to: '' }
    const last = new Date(Date.UTC(y, mo, 0)).getUTCDate()
    return { from: `${m}-01`, to: `${m}-${String(last).padStart(2, '0')}` }
  }

  function monthLabel(m: string): string {
    if (!m) return '—'
    const d = new Date(`${m}-01T00:00:00Z`)
    return d.toLocaleDateString('id-ID', { month: 'long', year: 'numeric', timeZone: 'UTC' })
  }

  function fmtRp(v: number): string {
    return new Intl.NumberFormat('id-ID', {
      style: 'currency',
      currency: 'IDR',
      maximumFractionDigits: 0,
    }).format(v || 0)
  }

  function fmtDays(v: number): string {
    return `${fmtNumber(v, 0)} hari`
  }

  function delta(a: number, b: number): number | null {
    if (!a) return b ? null : 0
    return ((b - a) / Math.abs(a)) * 100
  }

  function deltaText(a: number, b: number): string {
    const d = delta(a, b)
    if (d === null) return 'baru'
    const sign = d > 0 ? '+' : ''
    return `${sign}${fmtNumber(d, 0)}%`
  }

  onMount(async () => {
    try {
      const r = await api.devices()
      devices = r.devices
      if (devices.length) {
        aDevice = devices[0].id
        bDevice = devices.length > 1 ? devices[1].id : devices[0].id
      }
      aMonth = monthKey(-1)
      bMonth = monthKey(-2)
      error = ''
      if (devices.length) await runCompare()
    } catch (e) {
      error = e instanceof Error ? e.message : 'Gagal memuat perangkat.'
    } finally {
      loading = false
    }
  })

  async function runCompare() {
    error = ''
    if (!aDevice) {
      error = 'Pilih perangkat terlebih dahulu.'
      return
    }
    if (mode === 'device' && !bDevice) {
      error = 'Pilih perangkat pembanding.'
      return
    }
    const aR = monthRange(aMonth)
    const bR = mode === 'period' ? monthRange(bMonth) : aR
    if (!aR.from || !bR.from) {
      error = 'Pilih periode yang valid.'
      return
    }
    busy = true
    try {
      result = await api.compare({
        aDevice,
        aFrom: aR.from,
        aTo: aR.to,
        bDevice: mode === 'period' ? aDevice : bDevice,
        bFrom: bR.from,
        bTo: bR.to,
      })
    } catch (e) {
      result = null
      error = e instanceof ApiError ? e.message : 'Gagal membandingkan data.'
    } finally {
      busy = false
    }
  }

  function swap() {
    if (mode === 'period') {
      const t = aMonth
      aMonth = bMonth
      bMonth = t
    } else {
      const t = aDevice
      aDevice = bDevice
      bDevice = t
    }
    runCompare()
  }

  $: hasTariff = !!(result && (result.a.hasTariff || result.b.hasTariff))

  $: metrics = result
    ? ([
        { label: 'Total PV', a: result.a.totals.pvKwh, b: result.b.totals.pvKwh, format: fmtKwh },
        { label: 'Total beban', a: result.a.totals.loadKwh, b: result.b.totals.loadKwh, format: fmtKwh },
        { label: 'Charge baterai', a: result.a.totals.battChargeKwh, b: result.b.totals.battChargeKwh, format: fmtKwh },
        { label: 'Discharge baterai', a: result.a.totals.battDischargeKwh, b: result.b.totals.battDischargeKwh, format: fmtKwh },
        { label: 'Impor grid', a: result.a.totals.gridImportKwh, b: result.b.totals.gridImportKwh, format: fmtKwh },
        { label: 'Ekspor grid', a: result.a.totals.gridExportKwh, b: result.b.totals.gridExportKwh, format: fmtKwh },
        { label: 'PV puncak', a: result.a.totals.pvPeakW, b: result.b.totals.pvPeakW, format: (v) => fmtW(v) },
        { label: 'Beban puncak', a: result.a.totals.loadPeakW, b: result.b.totals.loadPeakW, format: (v) => fmtW(v) },
        { label: 'SOC rata-rata', a: result.a.totals.socAvg, b: result.b.totals.socAvg, format: (v) => `${fmtNumber(v, 1)}%` },
        { label: 'Suhu maksimum', a: result.a.totals.tempMaxC, b: result.b.totals.tempMaxC, format: (v) => `${fmtNumber(v, 1)} °C` },
        { label: 'PV per kW terpasang', a: result.a.totals.pvPerKw, b: result.b.totals.pvPerKw, format: (v) => `${fmtNumber(v, 1)} kWh/kW` },
        { label: 'Cakupan data', a: result.a.totals.coveragePct, b: result.b.totals.coveragePct, format: (v) => `${fmtNumber(v, 0)}%` },
        ...(hasTariff
          ? ([
              { label: 'Biaya impor', a: result.a.totals.importCost, b: result.b.totals.importCost, format: fmtRp, lowerBetter: true },
              { label: 'Nilai ekspor', a: result.a.totals.exportValue, b: result.b.totals.exportValue, format: fmtRp },
              { label: 'Biaya bersih', a: result.a.totals.netCost, b: result.b.totals.netCost, format: fmtRp, lowerBetter: true },
              { label: 'Estimasi hemat', a: result.a.totals.savings, b: result.b.totals.savings, format: fmtRp },
            ] as Metric[])
          : ([] as Metric[])),
      ] as Metric[])
    : ([] as Metric[])

  $: aligned = (() => {
    if (!result) return []
    if (mode === 'device') {
      const mapA = new Map(result.a.daily.map((d) => [d.day, d]))
      const mapB = new Map(result.b.daily.map((d) => [d.day, d]))
      const days = Array.from(new Set([...mapA.keys(), ...mapB.keys()])).sort()
      return days.map((day) => {
        const a = mapA.get(day)
        const b = mapB.get(day)
        return {
          label: day.slice(5),
          aPv: a?.pvKwh || 0,
          bPv: b?.pvKwh || 0,
          aLoad: a?.loadKwh || 0,
          bLoad: b?.loadKwh || 0,
        }
      })
    }
    const n = Math.max(result.a.daily.length, result.b.daily.length)
    return Array.from({ length: n }, (_, i) => {
      const a = result!.a.daily[i]
      const b = result!.b.daily[i]
      return {
        label: String(i + 1),
        aPv: a?.pvKwh || 0,
        bPv: b?.pvKwh || 0,
        aLoad: a?.loadKwh || 0,
        bLoad: b?.loadKwh || 0,
      }
    })
  })()

  function exportCsv() {
    if (!result) return
    const head = [
      'sisi', 'perangkat', 'dari', 'sampai', 'tanggal',
      'pv_kwh', 'load_kwh', 'batt_charge_kwh', 'batt_discharge_kwh',
      'grid_import_kwh', 'grid_export_kwh', 'pv_peak_w', 'load_peak_w',
      'soc_min', 'soc_max', 'import_cost', 'savings',
    ]
    const rows: string[] = [head.join(',')]
    for (const [side, data] of [['A', result.a], ['B', result.b]] as const) {
      for (const d of data.daily) {
        rows.push([
          side, data.deviceName, data.from, data.to, d.day,
          d.pvKwh, d.loadKwh, d.battChargeKwh, d.battDischargeKwh,
          d.gridImportKwh, d.gridExportKwh, d.pvPeakW, d.loadPeakW,
          d.socMin, d.socMax, d.importCost, d.savings,
        ].join(','))
      }
    }
    const blob = new Blob([rows.join('\n')], { type: 'text/csv;charset=utf-8' })
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url
    a.download = `perbandingan-${result.a.from}-${result.b.to}.csv`
    a.click()
    URL.revokeObjectURL(url)
  }
</script>

<div class="page">
  <div class="page-head">
    <div>
      <h1 class="page-title">Perbandingan</h1>
      <p class="page-sub">Adu dua periode atau dua perangkat dengan ringkasan harian.</p>
    </div>
    <div class="page-actions">
      <button class="btn btn-sm" type="button" on:click={swap} disabled={busy}>
        <Icon name="refresh" size={14} /> Tukar A/B
      </button>
      <button class="btn btn-primary btn-sm" type="button" on:click={runCompare} disabled={busy || loading}>
        <Icon name="activity" size={14} /> {busy ? 'Menghitung…' : 'Bandingkan'}
      </button>
    </div>
  </div>

  {#if error}
    <div class="card card-pad" style="border-color:rgba(255,107,107,.35);margin-bottom:14px">
      <div class="tiny" style="color:var(--danger)">{error}</div>
    </div>
  {/if}

  <div class="card card-pad" style="margin-bottom:14px">
    <div class="row-between wrap" style="margin-bottom:14px">
      <div class="tabs">
        <button class="tab" class:active={mode === 'period'} type="button" on:click={() => { mode = 'period'; runCompare() }}>
          Waktu berbeda
        </button>
        <button class="tab" class:active={mode === 'device'} type="button" on:click={() => { mode = 'device'; runCompare() }}>
          Perangkat berbeda
        </button>
      </div>
      <span class="tiny muted">Data dari ringkasan harian</span>
    </div>

    <div class="form-grid">
      {#if mode === 'period'}
        <div class="field full">
          <label class="label" for="cmp-device">Perangkat</label>
          <select id="cmp-device" class="select" bind:value={aDevice} on:change={runCompare}>
            {#each devices as d}
              <option value={d.id}>{d.name} · {d.vendor} {d.model}</option>
            {/each}
          </select>
        </div>
        <div class="field">
          <label class="label" for="cmp-a">Periode A</label>
          <input id="cmp-a" class="input" type="month" bind:value={aMonth} />
          <div class="hint">{monthLabel(aMonth)}</div>
        </div>
        <div class="field">
          <label class="label" for="cmp-b">Periode B</label>
          <input id="cmp-b" class="input" type="month" bind:value={bMonth} />
          <div class="hint">{monthLabel(bMonth)}</div>
        </div>
      {:else}
        <div class="field">
          <label class="label" for="cmp-da">Perangkat A</label>
          <select id="cmp-da" class="select" bind:value={aDevice} on:change={runCompare}>
            {#each devices as d}
              <option value={d.id}>{d.name}</option>
            {/each}
          </select>
        </div>
        <div class="field">
          <label class="label" for="cmp-db">Perangkat B</label>
          <select id="cmp-db" class="select" bind:value={bDevice} on:change={runCompare}>
            {#each devices as d}
              <option value={d.id}>{d.name}</option>
            {/each}
          </select>
        </div>
        <div class="field">
          <label class="label" for="cmp-month">Periode</label>
          <input id="cmp-month" class="input" type="month" bind:value={aMonth} />
          <div class="hint">{monthLabel(aMonth)}</div>
        </div>
      {/if}
    </div>
  </div>

  {#if loading}
    <div class="empty">Memuat data…</div>
  {:else if result}
    <div class="grid grid-2" style="margin-bottom:14px">
      <div class="stat">
        <div class="stat-top">Total PV · A</div>
        <div class="stat-value" style="font-size:24px">{fmtKwh(result.a.totals.pvKwh)}</div>
        <div class="stat-foot">{result.a.deviceName} · {monthLabel(aMonth)}</div>
      </div>
      <div class="stat">
        <div class="stat-top">Total PV · B</div>
        <div class="stat-value" style="font-size:24px">{fmtKwh(result.b.totals.pvKwh)}</div>
        <div class="stat-foot">
          {result.b.deviceName} · {mode === 'period' ? monthLabel(bMonth) : monthLabel(aMonth)}
        </div>
      </div>
    </div>

    <div class="card card-pad" style="margin-bottom:14px">
      <div class="row-between" style="margin-bottom:12px">
        <div class="card-title">Ringkasan</div>
        <button class="btn btn-sm" type="button" on:click={exportCsv}>
          <Icon name="download" size={14} /> CSV
        </button>
      </div>
      <div style="overflow-x:auto">
        <table class="table">
          <thead>
            <tr>
              <th>Metrik</th>
              <th style="text-align:right">A</th>
              <th style="text-align:right">B</th>
              <th style="text-align:right">Selisih</th>
            </tr>
          </thead>
          <tbody>
            {#each metrics as m}
              {@const d = delta(m.a, m.b)}
              <tr>
                <td>{m.label}</td>
                <td style="text-align:right">{m.format(m.a)}</td>
                <td style="text-align:right">{m.format(m.b)}</td>
                <td
                  style={`text-align:right;font-weight:650;color:${
                    d === null ? 'var(--muted)' : d === 0 ? 'var(--muted)' : (d > 0) !== !!m.lowerBetter ? 'var(--ok)' : 'var(--danger)'
                  }`}
                >
                  {deltaText(m.a, m.b)}
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
      <div class="tiny muted" style="margin-top:10px">
        Data A {result.a.totals.days} hari ({fmtNumber(result.a.totals.coveragePct, 0)}% cakupan) ·
        Data B {result.b.totals.days} hari ({fmtNumber(result.b.totals.coveragePct, 0)}% cakupan).
        {#if !hasTariff}
          Isi tarif listrik per perangkat untuk melihat estimasi Rupiah.
        {/if}
      </div>
    </div>

    <div class="grid grid-2" style="margin-bottom:14px">
      <div class="card card-pad">
        <div class="card-title">Energi PV harian</div>
        <div class="card-sub" style="margin-bottom:10px">A vs B per tanggal.</div>
        <BarChart
          data={aligned}
          bars={[
            { key: 'aPv', label: `A · ${result.a.deviceName}`, color: '#38e0b0' },
            { key: 'bPv', label: `B · ${result.b.deviceName}`, color: '#5aa8ff' },
          ]}
          height={200}
        />
      </div>
      <div class="card card-pad">
        <div class="card-title">Beban harian</div>
        <div class="card-sub" style="margin-bottom:10px">A vs B per tanggal.</div>
        <BarChart
          data={aligned}
          bars={[
            { key: 'aLoad', label: `A · ${result.a.deviceName}`, color: '#d8a657' },
            { key: 'bLoad', label: `B · ${result.b.deviceName}`, color: '#c678dd' },
          ]}
          height={200}
        />
      </div>
    </div>

    <div class="card card-pad">
      <div class="card-title">Catatan perbandingan</div>
      <div class="tiny muted" style="line-height:1.7;margin-top:8px">
        Grafik "waktu berbeda" dipasangkan berdasarkan urutan tanggal (tanggal 1, 2, …),
        jadi bulan dengan 30 dan 31 hari tetap sejajar. Untuk perbandingan yang adil,
        perhatikan cakupan data: perangkat yang sering offline akan tampak lebih kecil.
        Daya puncak diambil dari data harian, bukan rata-rata.
      </div>
    </div>
  {:else if !busy}
    <div class="empty">Pilih periode lalu tekan Bandingkan.</div>
  {/if}
</div>
