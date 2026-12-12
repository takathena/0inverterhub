<script lang="ts">
  import { onMount } from 'svelte'
  import BarChart from '../components/BarChart.svelte'
  import Chart from '../components/Chart.svelte'
  import EnergyFlow from '../components/EnergyFlow.svelte'
  import Icon from '../components/Icon.svelte'
  import Modal from '../components/Modal.svelte'
  import { ApiError, api } from '../lib/api'
  import { navigate, route } from '../lib/router'
  import { lastEvent, notify } from '../lib/stores'
  import type {
    Command,
    Daily,
    DashboardData,
    SeriesPoint,
    SettingsData,
    WritableSpec,
  } from '../lib/types'
  import {
    batteryLabel,
    fmtDate,
    fmtDateTime,
    fmtKwh,
    fmtPct,
    fmtTemp,
    fmtTime,
    fmtVolt,
    fmtW,
    severityLabel,
    statusClass,
    statusLabel,
    timeAgo,
  } from '../lib/utils'

  let id = $route.id || ''

  let data: DashboardData | null = null
  let settings: SettingsData | null = null
  let commands: Command[] = []
  let loading = true
  let error = ''
  let tab = 'ringkasan'

  let seriesMode = '24h'
  let series: SeriesPoint[] = []
  let seriesLoading = false
  let customFrom = ''
  let customTo = ''

  let drafts: Record<string, any> = {}
  let savingKey = ''
  let dangerSpec: WritableSpec | null = null
  let dangerValue = null as any

  // Perintah setting yang sedang menunggu ack (read-back) dari gateway.
  interface PendingAck {
    commandId: string
    specId: string
    label: string
    valueText: string
    submittedAt: number
    warned: boolean
  }
  let pendingAcks: Record<string, PendingAck> = {}
  let ackWatchTimer: ReturnType<typeof setInterval> | null = null

  let token = ''
  let tokenLoading = false
  let regenOpen = false
  let regenBusy = false

  let editOpen = false
  let editError = ''
  let editSaving = false
  let editForm = {
    name: '',
    serial: '',
    location: '',
    timezone: 'Asia/Jakarta',
    pollIntervalSec: 30,
    ratedW: 0,
    tariffPerKwh: 0,
    exportTariffPerKwh: 0,
  }

  let deleteOpen = false
  let deleteText = ''
  let deleteBusy = false

  let liveTimer: ReturnType<typeof setTimeout> | null = null

  $: chartXMode = (seriesMode === '24h' ? 'time' : 'date') as 'time' | 'date'

  async function load(silent = false) {
    if (!silent) loading = true
    try {
      const [dash, set, cmds] = await Promise.all([
        api.dashboard(id),
        api.settings(id),
        api.commands(id),
      ])
      data = dash
      settings = set
      commands = cmds.commands
      initDrafts(set)
      if (seriesMode !== '30d' && seriesMode !== '1y' && seriesMode !== 'custom') {
        series = seriesMode === '24h' ? dash.series24 : dash.series7d
      } else {
        await loadSeries(seriesMode)
      }
      error = ''
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Gagal memuat perangkat.'
    } finally {
      loading = false
    }
  }

  onMount(() => {
    if (!id) {
      navigate('/devices')
      return
    }
    load()
    return () => {
      if (liveTimer) clearTimeout(liveTimer)
      stopAckWatch()
    }
  })

  $: if ($route.id && $route.id !== id) {
    id = $route.id
    tab = 'ringkasan'
    pendingAcks = {}
    stopAckWatch()
    load()
  }

  $: if ($lastEvent && data && $lastEvent.deviceId === id) {
    handleLive($lastEvent)
  }

  function handleLive(ev: any) {
    if (ev.type === 'reading' && ev.reading) {
      data = {
        ...data!,
        latest: ev.reading,
        device: {
          ...data!.device,
          status: 'online',
          lastSeenAt: ev.reading.ts || new Date().toISOString(),
        },
      }
      if (tab === 'perintah' || tab === 'pengaturan') {
        if (liveTimer) clearTimeout(liveTimer)
        liveTimer = setTimeout(async () => {
          try {
            const [set, cmds] = await Promise.all([api.settings(id), api.commands(id)])
            settings = set
            commands = cmds.commands
            checkCommandAcks(cmds.commands)
          } catch {
            /* abaikan */
          }
        }, 1200)
      }
    } else if (ev.type === 'alert' && ev.alert) {
      data = {
        ...data!,
        alerts: [ev.alert, ...data!.alerts].slice(0, 20),
      }
    }
  }

  function normalizeNumber(spec: WritableSpec, v: any): number {
    let n = Number(v)
    if (!Number.isFinite(n)) n = spec.min ?? 0
    // Register float32 bisa menghasilkan 56.400001525878906; tampilkan sesuai
    // presisi step/skala supaya input tidak terlihat rusak.
    const step = spec.step ?? spec.scale ?? 1
    const decimals = Math.min(4, Math.max(0, Math.ceil(-Math.log10(Math.abs(step))) + (String(step).includes('.') ? 0 : 0)))
    const p = Math.pow(10, Number.isFinite(decimals) ? decimals : 0)
    return Math.round(n * p) / p
  }

  function minutesToTime(v: number): string {
    const m = Math.max(0, Math.min(1439, Math.round(Number(v) || 0)))
    return `${String(Math.floor(m / 60)).padStart(2, '0')}:${String(m % 60).padStart(2, '0')}`
  }

  function timeToMinutes(v: string): number {
    const [h, m] = String(v).split(':').map(Number)
    if (!Number.isFinite(h) || !Number.isFinite(m)) return 0
    return Math.max(0, Math.min(1439, h * 60 + m))
  }

  function initDrafts(s: SettingsData) {
    const d: Record<string, any> = {}
    for (const w of s.writable) {
      let v = s.values[w.id]
      if (v === undefined || v === null) {
        if (w.type === 'bool') v = false
        else if (w.options && w.options.length) v = w.options[0]
        else if (w.choices && w.choices.length) v = w.choices[0].label
        else v = w.min ?? 0
      }
      if (w.type === 'number') v = normalizeNumber(w, v)
      d[w.id] = v
    }
    drafts = d
  }

  function isoDate(d: Date): string {
    return d.toISOString().slice(0, 10)
  }

  async function loadSeries(mode: string = seriesMode) {
    seriesMode = mode
    if (!data) return
    if (mode === '24h') {
      series = data.series24
      return
    }
    if (mode === '7d') {
      series = data.series7d
      return
    }
    seriesLoading = true
    try {
      const now = new Date()
      let from = new Date(now.getTime() - 30 * 86400000)
      let to = now
      if (mode === '1y') {
        from = new Date(now.getTime() - 365 * 86400000)
      } else if (mode === 'custom') {
        if (!customFrom || !customTo) {
          customFrom = isoDate(new Date(now.getTime() - 30 * 86400000))
          customTo = isoDate(now)
        }
        from = new Date(`${customFrom}T00:00:00Z`)
        to = new Date(`${customTo}T23:59:59Z`)
        if (!(from < to)) {
          notify('Tanggal awal harus sebelum tanggal akhir.', 'warning')
          seriesLoading = false
          return
        }
      }
      const r = await api.series(id, from.toISOString(), to.toISOString(), 'auto')
      series = r.series as SeriesPoint[]
    } catch (e) {
      notify(e instanceof Error ? e.message : 'Gagal memuat grafik.', 'error')
    } finally {
      seriesLoading = false
    }
  }

  function draftValue(spec: WritableSpec): any {
    return drafts[spec.id]
  }

  function isOn(spec: WritableSpec): boolean {
    const v = drafts[spec.id]
    return v === true || v === 1 || v === '1' || v === 'true'
  }

  function toggleBool(spec: WritableSpec) {
    drafts = { ...drafts, [spec.id]: !isOn(spec) }
  }

  function setDraft(spec: WritableSpec, value: any) {
    drafts = { ...drafts, [spec.id]: value }
  }

  function flagNumber(spec: WritableSpec): number {
    const v = Number(drafts[spec.id] ?? 0)
    return Number.isFinite(v) ? v : 0
  }

  function toggleFlag(spec: WritableSpec, bit: number) {
    const cur = flagNumber(spec)
    const next = cur ^ (1 << bit)
    setDraft(spec, next)
  }

  function formatSettingValue(spec: WritableSpec, value: any): string {
    if (spec.type === 'bool') {
      const on = value === true || value === 1 || value === '1' || value === 'true'
      return on ? 'Aktif' : 'Nonaktif'
    }
    if (spec.choices?.length) {
      const c = spec.choices.find((x) => x.label === String(value) || String(x.value) === String(value))
      return c ? c.label : String(value)
    }
    if (spec.type === 'time') return minutesToTime(Number(value))
    if (spec.flags?.length) {
      const bits = spec.flags.filter((f) => Number(value) & (1 << f.bit)).map((f) => f.label)
      return bits.length ? bits.join(', ') : String(value)
    }
    if (spec.options?.length) return String(value)
    return String(normalizeNumber(spec, value))
  }

  function isAwaiting(specId: string): boolean {
    return Object.values(pendingAcks).some((p) => p.specId === specId)
  }

  function stopAckWatch() {
    if (ackWatchTimer) {
      clearInterval(ackWatchTimer)
      ackWatchTimer = null
    }
  }

  function startAckWatch() {
    if (ackWatchTimer) return
    ackWatchTimer = setInterval(pollCommandAcks, 2000)
  }

  async function pollCommandAcks() {
    if (!Object.keys(pendingAcks).length) {
      stopAckWatch()
      return
    }
    try {
      const [set, cmds] = await Promise.all([api.settings(id), api.commands(id)])
      settings = set
      commands = cmds.commands
      checkCommandAcks(cmds.commands)
    } catch {
      /* abaikan, coba lagi siklus berikutnya */
    }
  }

  // Popup Berhasil/Gagal hanya setelah status terminal dari gateway diterima.
  function checkCommandAcks(list: Command[]) {
    if (!Object.keys(pendingAcks).length) return
    const next: Record<string, PendingAck> = { ...pendingAcks }
    const now = Date.now()
    for (const [cid, p] of Object.entries(pendingAcks)) {
      const cmd = list.find((c) => c.id === cid)
      if (cmd?.status === 'ack_ok') {
        notify(
          `Berhasil: "${p.label}" diubah menjadi ${p.valueText} — terkonfirmasi read-back dari gateway.`,
          'success',
          8000,
        )
        delete next[cid]
        continue
      }
      if (cmd?.status === 'ack_fail') {
        notify(
          `Gagal: "${p.label}" tidak diterapkan.${cmd.detail ? ` ${cmd.detail}` : ''}`,
          'error',
          10000,
        )
        delete next[cid]
        continue
      }
      if (cmd?.status === 'expired') {
        notify(
          `Tidak dikonfirmasi: "${p.label}" kedaluwarsa sebelum gateway membalas. Cek koneksi gateway/inverter, lalu coba lagi.`,
          'warning',
          10000,
        )
        delete next[cid]
        continue
      }
      if (!p.warned && now - p.submittedAt > 60_000) {
        next[cid] = { ...p, warned: true }
        notify(
          `Belum ada konfirmasi: "${p.label}" belum dibalas gateway. Perintah tetap di antrean — pantau di tab Perintah.`,
          'warning',
          10000,
        )
      }
    }
    pendingAcks = next
    if (!Object.keys(pendingAcks).length) stopAckWatch()
  }

  async function applySetting(spec: WritableSpec, value: any, confirmDanger = false) {
    savingKey = spec.id
    try {
      const res = await api.setSetting(id, spec.id, value, confirmDanger)
      const valueText = formatSettingValue(spec, value)
      pendingAcks = {
        ...pendingAcks,
        [res.commandId]: {
          commandId: res.commandId,
          specId: spec.id,
          label: spec.label,
          valueText,
          submittedAt: Date.now(),
          warned: false,
        },
      }
      notify(
        `Perintah "${spec.label}" = ${valueText} dikirim — menunggu konfirmasi gateway…`,
        'info',
        6000,
      )
      startAckWatch()
      dangerSpec = null
      dangerValue = null
      const [set, cmds] = await Promise.all([api.settings(id), api.commands(id)])
      settings = set
      commands = cmds.commands
      checkCommandAcks(cmds.commands)
    } catch (e) {
      notify(
        `Gagal mengirim perintah "${spec.label}". ${e instanceof ApiError ? e.message : 'Coba lagi.'}`,
        'error',
        10000,
      )
    } finally {
      savingKey = ''
    }
  }

  function requestApply(spec: WritableSpec) {
    const value = draftValue(spec)
    if (spec.danger) {
      dangerSpec = spec
      dangerValue = value
      return
    }
    applySetting(spec, value)
  }

  function confirmDangerApply() {
    if (!dangerSpec) return
    applySetting(dangerSpec, dangerValue, true)
  }

  async function refreshSettings() {
    try {
      const set = await api.settings(id)
      settings = set
      initDrafts(set)
      notify('Nilai setting dimuat ulang dari perangkat.', 'info')
    } catch (e) {
      notify(e instanceof Error ? e.message : 'Gagal memuat setting.', 'error')
    }
  }

  async function revealToken() {
    tokenLoading = true
    try {
      const r = await api.revealToken(id)
      token = r.token
    } catch (e) {
      notify(e instanceof ApiError ? e.message : 'Gagal menampilkan token.', 'error')
    } finally {
      tokenLoading = false
    }
  }

  async function copyToken() {
    if (!token) return
    try {
      await navigator.clipboard.writeText(token)
      notify('Token disalin.', 'success')
    } catch {
      notify('Clipboard tidak tersedia.', 'warning')
    }
  }

  async function regenerate() {
    regenBusy = true
    try {
      const r = await api.regenerateToken(id)
      token = r.token
      regenOpen = false
      notify('Token baru dibuat. Perbarui firmware gateway.', 'warning')
      if (data) {
        data = { ...data, device: { ...data.device, tokenHint: r.token.slice(-4) } }
      }
    } catch (e) {
      notify(e instanceof ApiError ? e.message : 'Gagal membuat token baru.', 'error')
    } finally {
      regenBusy = false
    }
  }

  function openEdit() {
    if (!data) return
    editForm = {
      name: data.device.name,
      serial: data.device.serial || '',
      location: data.device.location || '',
      timezone: data.device.timezone,
      pollIntervalSec: data.device.pollIntervalSec,
      ratedW: data.device.ratedW,
      tariffPerKwh: data.device.tariffPerKwh || 0,
      exportTariffPerKwh: data.device.exportTariffPerKwh || 0,
    }
    editError = ''
    editOpen = true
  }

  async function saveEdit() {
    editError = ''
    if (!editForm.name.trim()) {
      editError = 'Nama perangkat wajib diisi.'
      return
    }
    editSaving = true
    try {
      await api.updateDevice(id, {
        name: editForm.name.trim(),
        serial: editForm.serial.trim(),
        location: editForm.location.trim(),
        timezone: editForm.timezone,
        pollIntervalSec: Number(editForm.pollIntervalSec) || 30,
        ratedW: Number(editForm.ratedW) || 0,
        tariffPerKwh: Number(editForm.tariffPerKwh) || 0,
        exportTariffPerKwh: Number(editForm.exportTariffPerKwh) || 0,
      })
      editOpen = false
      notify('Perangkat diperbarui.', 'success')
      await load(true)
    } catch (e) {
      editError = e instanceof ApiError ? e.message : 'Gagal menyimpan perubahan.'
    } finally {
      editSaving = false
    }
  }

  async function doDelete() {
    if (!data || deleteText.trim() !== data.device.name) return
    deleteBusy = true
    try {
      await api.deleteDevice(id)
      notify('Perangkat dihapus.', 'success')
      navigate('/devices')
    } catch (e) {
      notify(e instanceof ApiError ? e.message : 'Gagal menghapus perangkat.', 'error')
    } finally {
      deleteBusy = false
    }
  }

  function cmdClass(status: string): string {
    if (status === 'ack_ok') return 'badge badge-ok'
    if (status === 'ack_fail') return 'badge badge-danger'
    if (status === 'expired') return 'badge badge-muted'
    if (status === 'sent') return 'badge badge-info'
    return 'badge badge-warn'
  }

  function cmdLabel(status: string): string {
    switch (status) {
      case 'pending':
        return 'menunggu'
      case 'sent':
        return 'terkirim'
      case 'ack_ok':
        return 'berhasil'
      case 'ack_fail':
        return 'gagal'
      case 'expired':
        return 'kedaluwarsa'
      default:
        return status
    }
  }

  $: latest = data?.latest || null
  $: device = data?.device
  $: today = data?.today
  $: daily = data?.daily || []
  $: powerLines = [
    { key: 'pvW', label: 'PV', color: '#38e0b0' },
    { key: 'loadW', label: 'Beban', color: '#5aa8ff' },
    { key: 'gridW', label: 'Grid', color: '#ffb347' },
  ]
  $: battLines = [{ key: 'battW', label: 'Daya baterai', color: '#a78bfa' }]
  $: envLines = [
    { key: 'soc', label: 'SOC (%)', color: '#38e0b0' },
    { key: 'tempC', label: 'Suhu inverter (°C)', color: '#ffb347' },
    { key: 'roomTempC', label: 'Suhu ruangan (°C)', color: '#f778ba' },
  ]
  $: energyBars = daily.map((d: Daily) => ({
    label: fmtDate(d.day + 'T00:00:00'),
    pv: d.pvKwh,
    load: d.loadKwh,
    grid: d.gridImportKwh,
  }))
  $: totals = daily.reduce(
    (a, d) => {
      a.pv += d.pvKwh
      a.load += d.loadKwh
      a.charge += d.battChargeKwh
      a.discharge += d.battDischargeKWh
      a.imp += d.gridImportKwh
      a.exp += d.gridExportKwh
      return a
    },
    { pv: 0, load: 0, charge: 0, discharge: 0, imp: 0, exp: 0 },
  )
</script>

<svelte:head>
  <title>{device ? device.name + ' — InverterHub' : 'Perangkat — InverterHub'}</title>
</svelte:head>

<div class="page">
  <div class="page-head">
    <div style="min-width:0">
      <div class="row wrap" style="gap:9px;margin-bottom:7px">
        <a class="btn btn-sm" href="#/devices"><Icon name="arrow-left" size={14} /> Perangkat</a>
        {#if device}
          <span class={statusClass(device.status)}>{statusLabel(device.status)}</span>
        {/if}
      </div>
      <h1 class="page-title">{device?.name || 'Memuat…'}</h1>
      <p class="page-sub">
        {#if device}
          {device.vendor} {device.model} · {device.location || 'tanpa lokasi'} · terakhir
          {timeAgo(device.lastSeenAt)}
        {/if}
      </p>
    </div>
    <div class="page-actions">
      <button class="btn btn-sm" type="button" on:click={() => load()} disabled={loading}>
        <Icon name="refresh" size={14} /> Segarkan
      </button>
    </div>
  </div>

  {#if error}
    <div class="card card-pad" style="border-color:rgba(255,95,109,.35);color:#ffb3b9;margin-bottom:16px">
      {error}
    </div>
  {/if}

  <div class="tabs" style="margin-bottom:16px">
    {#each [
      ['ringkasan', 'Ringkasan'],
      ['grafik', 'Grafik'],
      ['energi', 'Energi'],
      ['pengaturan', 'Pengaturan'],
      ['perintah', 'Perintah'],
      ['info', 'Info'],
    ] as [key, label]}
      <button class="tab" class:active={tab === key} type="button" on:click={() => (tab = key)}>
        {label}
      </button>
    {/each}
  </div>

  {#if loading && !data}
    <div class="grid grid-4" style="margin-bottom:16px">
      {#each [1, 2, 3, 4] as i}
        <div class="skeleton" style="height:106px"></div>
      {/each}
    </div>
    <div class="skeleton" style="height:280px"></div>
  {:else if data && device}
    {#if tab === 'ringkasan'}
      <div class="grid grid-4" style="margin-bottom:14px">
        <div class="stat" style="--glow:rgba(56,224,176,.18)">
          <div class="stat-top"><span class="stat-icon"><Icon name="sun" size={16} /></span> PV</div>
          <div class="stat-value" style="color:#6ff2cf">{fmtW(latest?.pvW)}</div>
          <div class="stat-foot">{fmtKwh(today?.pvKwh)} hari ini</div>
        </div>
        <div class="stat" style="--glow:rgba(90,168,255,.18)">
          <div class="stat-top"><span class="stat-icon" style="color:var(--accent-2)"><Icon name="activity" size={16} /></span> Beban</div>
          <div class="stat-value" style="color:#9ac8ff">{fmtW(latest?.loadW)}</div>
          <div class="stat-foot">{fmtKwh(today?.loadKwh)} hari ini</div>
        </div>
        <div class="stat" style="--glow:rgba(167,139,250,.18)">
          <div class="stat-top"><span class="stat-icon" style="color:var(--accent-3)"><Icon name="battery" size={16} /></span> Baterai</div>
          <div class="stat-value" style="color:#c4b5fd">{fmtPct(latest?.soc)}</div>
          <div class="stat-foot">{fmtW(latest?.battW)} · {batteryLabel(latest?.battW)}</div>
        </div>
        <div class="stat" style="--glow:rgba(255,179,71,.16)">
          <div class="stat-top"><span class="stat-icon" style="color:var(--warn)"><Icon name="plug" size={16} /></span> Grid</div>
          <div class="stat-value" style="color:#ffd08a">{fmtW(latest?.gridW)}</div>
          <div class="stat-foot">{fmtVolt(latest?.gridV)} · {fmtTemp(latest?.tempC)}</div>
        </div>
      </div>

      <div style="margin-bottom:14px">
        <EnergyFlow
          pvW={latest?.pvW}
          loadW={latest?.loadW}
          battW={latest?.battW}
          soc={latest?.soc}
          gridW={latest?.gridW}
          latestTs={latest?.ts}
        />
      </div>

      <div class="split" style="margin-bottom:14px">
        <div class="stack">
          <div class="card card-pad">
            <div class="row-between">
              <div>
                <div class="card-title">Telemetri terkini</div>
                <div class="card-sub">{latest ? fmtDateTime(latest.ts) : 'belum ada data'}</div>
              </div>
              {#if latest && (latest.fault > 0 || latest.warning > 0)}
                <span class="badge badge-danger">fault {latest.fault} · warn {latest.warning}</span>
              {:else}
                <span class="badge badge-ok">normal</span>
              {/if}
            </div>

            <div class="grid grid-4" style="margin-top:16px;gap:9px">
              <div class="mini-metric"><div class="mini-label">Tegangan baterai</div><div class="mini-value">{fmtVolt(latest?.batV)}</div></div>
              <div class="mini-metric"><div class="mini-label">Tegangan grid</div><div class="mini-value">{fmtVolt(latest?.gridV)}</div></div>
              <div class="mini-metric"><div class="mini-label">Suhu</div><div class="mini-value">{fmtTemp(latest?.tempC)}</div></div>
              <div class="mini-metric"><div class="mini-label">SOC</div><div class="mini-value">{fmtPct(latest?.soc)}</div></div>
              <div class="mini-metric"><div class="mini-label">Suhu ruangan</div><div class="mini-value" style="color:#f778ba">{fmtTemp(latest?.roomTempC)}</div></div>
              <div class="mini-metric"><div class="mini-label">Kelembaban</div><div class="mini-value" style="color:#f778ba">{fmtPct(latest?.roomHumidity)}</div></div>
            </div>

            <div class="divider"></div>

            <div class="grid grid-3" style="gap:9px">
              <div class="mini-metric"><div class="mini-label">Charge hari ini</div><div class="mini-value">{fmtKwh(today?.battChargeKwh)}</div></div>
              <div class="mini-metric"><div class="mini-label">Discharge hari ini</div><div class="mini-value">{fmtKwh(today?.battDischargeKWh)}</div></div>
              <div class="mini-metric"><div class="mini-label">Impor grid</div><div class="mini-value">{fmtKwh(today?.gridImportKwh)}</div></div>
            </div>
          </div>

          <div class="card card-pad">
            <div class="row-between" style="margin-bottom:12px">
              <div class="card-title">Alarm perangkat</div>
              <span class="badge">{data.alerts.length}</span>
            </div>
            {#if data.alerts.length === 0}
              <div class="tiny muted">Tidak ada alarm untuk perangkat ini.</div>
            {:else}
              <div class="stack" style="gap:9px">
                {#each data.alerts.slice(0, 6) as a}
                  <div class="row" style="align-items:flex-start;gap:8px">
                    <span class="live-dot" style={`margin-top:4px;background:${a.severity === 'critical' ? 'var(--danger)' : 'var(--warn)'};box-shadow:none;animation:none`}></span>
                    <div style="min-width:0;flex:1">
                      <div class="tiny" style="font-weight:600">{a.message}</div>
                      <div class="tiny muted">{severityLabel(a.severity)} · {timeAgo(a.ts)}</div>
                    </div>
                  </div>
                {/each}
              </div>
            {/if}
          </div>
        </div>

        <div class="stack">
          <div class="card card-pad">
            <div class="card-title">Perangkat</div>
            <div class="kv" style="margin-top:14px">
              <dt>Profil</dt><dd>{device.profileKey}</dd>
              <dt>Protokol</dt><dd>{device.protocol || 'modbus-rtu'}</dd>
              <dt>Interval</dt><dd>{device.pollIntervalSec} detik</dd>
              <dt>Kapasitas</dt><dd>{device.ratedW ? fmtW(device.ratedW) : '—'}</dd>
              <dt>Zona waktu</dt><dd>{device.timezone}</dd>
              <dt>Serial</dt><dd>{device.serial || '—'}</dd>
              <dt>WiFi (SSID)</dt><dd>{device.wifiSsid || '—'}</dd>
              <dt>IP ESP32</dt><dd class="mono">{device.deviceIp || '—'}</dd>
            </div>
            <div class="divider"></div>
            <div class="row" style="gap:8px">
              <button class="btn btn-sm" type="button" on:click={openEdit}>
                <Icon name="edit" size={14} /> Ubah
              </button>
              <button class="btn btn-sm" type="button" on:click={() => (tab = 'info')}>
                <Icon name="key" size={14} /> Token
              </button>
            </div>
          </div>

          <div class="card card-pad">
            <div class="card-title">Statistik 24 jam</div>
            <div class="kv" style="margin-top:14px">
              <dt>PV minimum</dt><dd>{fmtW(data.stats.pvMin24)}</dd>
              <dt>PV maksimum</dt><dd>{fmtW(data.stats.pvMax24)}</dd>
              <dt>PV rata-rata</dt><dd>{fmtW(data.stats.pvAvg24)}</dd>
              <dt>Titik data</dt><dd>{data.stats.points24} (24 jam) · {data.stats.points7d} (7 hari)</dd>
            </div>
          </div>
        </div>
      </div>

    {:else if tab === 'grafik'}
      <div class="row-between wrap" style="margin-bottom:12px">
        <div class="tabs">
          {#each [['24h', '24 jam'], ['7d', '7 hari'], ['30d', '30 hari'], ['1y', '1 tahun'], ['custom', 'Kustom']] as [key, label]}
            <button class="tab" class:active={seriesMode === key} type="button" on:click={() => loadSeries(key)}>
              {label}
            </button>
          {/each}
        </div>
        {#if seriesLoading}<span class="tiny muted">Memuat…</span>{/if}
        <span class="tiny muted">{series.length} titik</span>
      </div>

      {#if seriesMode === 'custom'}
        <div class="card card-pad" style="margin-bottom:14px">
          <div class="row wrap" style="gap:10px;align-items:flex-end">
            <div class="field" style="min-width:170px">
              <label class="label" for="chart-from">Dari tanggal</label>
              <input id="chart-from" class="input" type="date" bind:value={customFrom} />
            </div>
            <div class="field" style="min-width:170px">
              <label class="label" for="chart-to">Sampai tanggal</label>
              <input id="chart-to" class="input" type="date" bind:value={customTo} />
            </div>
            <button class="btn btn-sm" type="button" on:click={() => loadSeries('custom')}>
              <Icon name="refresh" size={14} /> Terapkan
            </button>
          </div>
          <div class="hint" style="margin-top:8px">
            Rentang ≤ 7 hari memakai data mentah, ≤ 400 hari memakai ringkasan per jam,
            lebih lama memakai ringkasan harian.
          </div>
        </div>
      {/if}

      <div class="card card-pad" style="margin-bottom:14px">
        <div class="row-between" style="margin-bottom:6px">
          <div class="card-title">Daya (W)</div>
          <span class="badge">PV · Beban · Grid</span>
        </div>
        <Chart series={series} lines={powerLines} unit="W" decimals={0} xMode={chartXMode} height={260} />
      </div>

      <div class="grid grid-2" style="margin-bottom:14px">
        <div class="card card-pad">
          <div class="card-title">Daya baterai (W)</div>
          <div class="card-sub" style="margin-bottom:8px">Positif = discharge, negatif = charge.</div>
          <Chart series={series} lines={battLines} unit="W" decimals={0} zeroBase={false} xMode={chartXMode} height={210} />
        </div>
        <div class="card card-pad">
          <div class="card-title">SOC & suhu</div>
          <div class="card-sub" style="margin-bottom:8px">Persen dan derajat Celsius.</div>
          <Chart series={series} lines={envLines} decimals={1} zeroBase={false} xMode={chartXMode} height={210} />
        </div>
      </div>

      <div class="card card-pad">
        <div class="card-title">Energi harian</div>
        <div class="card-sub" style="margin-bottom:10px">30 hari terakhir.</div>
        <BarChart data={energyBars} bars={[{ key: 'pv', label: 'PV', color: '#38e0b0' }, { key: 'load', label: 'Beban', color: '#5aa8ff' }]} />
      </div>

    {:else if tab === 'energi'}
      <div class="grid grid-3" style="margin-bottom:14px">
        <div class="stat"><div class="stat-top">Total PV</div><div class="stat-value" style="font-size:24px">{fmtKwh(totals.pv)}</div><div class="stat-foot">30 hari</div></div>
        <div class="stat"><div class="stat-top">Total beban</div><div class="stat-value" style="font-size:24px">{fmtKwh(totals.load)}</div><div class="stat-foot">30 hari</div></div>
        <div class="stat"><div class="stat-top">Impor grid</div><div class="stat-value" style="font-size:24px">{fmtKwh(totals.imp)}</div><div class="stat-foot">Ekspor {fmtKwh(totals.exp)}</div></div>
      </div>

      <div class="card card-pad" style="margin-bottom:14px">
        <div class="card-title">Energi harian</div>
        <BarChart data={energyBars} bars={[{ key: 'pv', label: 'PV', color: '#38e0b0' }, { key: 'load', label: 'Beban', color: '#5aa8ff' }, { key: 'grid', label: 'Impor grid', color: '#ffb347' }]} decimals={2} />
      </div>

      <div class="card">
        <div class="table-wrap" style="border:0">
          <table class="table">
            <thead>
              <tr>
                <th>Tanggal</th><th>PV</th><th>Beban</th><th>Charge</th><th>Discharge</th><th>Impor</th><th>Ekspor</th>
              </tr>
            </thead>
            <tbody>
              {#each [...daily].reverse() as d}
                <tr>
                  <td class="mono">{fmtDate(d.day + 'T00:00:00')}</td>
                  <td class="mono" style="color:#8ef0d4">{fmtKwh(d.pvKwh)}</td>
                  <td class="mono">{fmtKwh(d.loadKwh)}</td>
                  <td class="mono">{fmtKwh(d.battChargeKwh)}</td>
                  <td class="mono">{fmtKwh(d.battDischargeKWh)}</td>
                  <td class="mono">{fmtKwh(d.gridImportKwh)}</td>
                  <td class="mono">{fmtKwh(d.gridExportKwh)}</td>
                </tr>
              {:else}
                <tr><td colspan="7" class="muted tiny">Belum ada data energi.</td></tr>
              {/each}
            </tbody>
          </table>
        </div>
      </div>

    {:else if tab === 'pengaturan'}
      <div class="row-between wrap" style="margin-bottom:12px">
        <div>
          <div class="card-title" style="font-size:15px">Setting inverter</div>
          <div class="card-sub">
            {settings ? `${settings.writable.length} setting tersedia` : ''}
            {settings?.syncedAt ? ` · sinkron ${fmtDateTime(settings.syncedAt)}` : ''}
          </div>
        </div>
        <button class="btn btn-sm" type="button" on:click={refreshSettings}>
          <Icon name="refresh" size={14} /> Muat nilai
        </button>
      </div>

      {#if !settings || settings.writable.length === 0}
        <div class="card empty">
          <div class="empty-icon"><Icon name="settings" size={22} /></div>
          <div class="tiny muted">Profil ini tidak mendefinisikan setting yang dapat ditulis.</div>
        </div>
      {:else}
        <div class="stack">
          {#each settings.writable as spec (spec.id)}
            {@const desired = settings.desired?.[spec.id]}
            {@const busy = savingKey === spec.id}
            {@const awaiting = isAwaiting(spec.id)}
            <div class="card card-pad">
              <div class="row-between wrap" style="gap:12px;align-items:flex-start">
                <div style="min-width:0;flex:1">
                  <div class="row wrap" style="gap:7px">
                    <span style="font-size:13.5px;font-weight:700">{spec.label}</span>
                    {#if spec.danger}<span class="badge badge-danger">berisiko</span>{/if}
                    {#if desired !== undefined}<span class="badge badge-warn">antrean</span>{/if}
                    {#if spec.flags?.length}<span class="badge">bit</span>{/if}
                  </div>
                  <div class="tiny muted" style="margin-top:3px">
                    reg {spec.reg} · {spec.id}
                    {#if spec.hint} · {spec.hint}{/if}
                  </div>
                  {#if spec.dangerNote}
                    <div class="tiny" style="color:#ffb3b9;margin-top:5px">{spec.dangerNote}</div>
                  {/if}
                </div>

                <div style="flex:none;min-width:180px">
                  {#if spec.type === 'bool'}
                    <button
                      class="switch"
                      class:on={isOn(spec)}
                      type="button"
                      aria-label={spec.label}
                      on:click={() => toggleBool(spec)}
                    ></button>
                  {:else if spec.options?.length}
                    <select
                      class="select"
                      value={draftValue(spec)}
                      on:change={(e) => setDraft(spec, e.currentTarget.value)}
                    >
                      {#each spec.options as opt}
                        <option value={opt}>{opt}</option>
                      {/each}
                    </select>
                  {:else if spec.choices?.length}
                    <select
                      class="select"
                      value={draftValue(spec)}
                      on:change={(e) => setDraft(spec, e.currentTarget.value)}
                    >
                      {#each spec.choices as c}
                        <option value={c.label}>{c.label} ({c.value})</option>
                      {/each}
                    </select>
                  {:else if spec.type === 'time'}
                    <input
                      class="input"
                      type="time"
                      value={minutesToTime(Number(draftValue(spec) ?? 0))}
                      on:input={(e) => setDraft(spec, timeToMinutes(e.currentTarget.value))}
                    />
                  {:else if spec.flags?.length}
                    <div class="stack" style="gap:5px">
                      {#each spec.flags as f}
                        <label class="tiny row" style="gap:7px;cursor:pointer">
                          <input
                            type="checkbox"
                            checked={(flagNumber(spec) & (1 << f.bit)) !== 0}
                            on:change={() => toggleFlag(spec, f.bit)}
                          />
                          {f.label}
                        </label>
                      {/each}
                    </div>
                  {:else}
                    <input
                      class="input"
                      type="number"
                      value={draftValue(spec)}
                      min={spec.min ?? undefined}
                      max={spec.max ?? undefined}
                      step={spec.step ?? 1}
                      on:input={(e) => setDraft(spec, Number(e.currentTarget.value))}
                    />
                    {#if spec.scale !== null && spec.scale !== undefined && spec.scale !== 1}
                      <div class="hint" style="margin-top:4px">skala {spec.scale}</div>
                    {/if}
                  {/if}
                </div>

                <button
                  class="btn btn-sm btn-primary"
                  type="button"
                  disabled={busy || awaiting}
                  on:click={() => requestApply(spec)}
                >
                  {awaiting ? 'Menunggu…' : busy ? '…' : 'Terapkan'}
                </button>
              </div>
            </div>
          {/each}
        </div>

        {#if settings.pending.length > 0}
          <div class="card card-pad" style="margin-top:14px">
            <div class="card-title">Antrean perintah</div>
            <div class="stack" style="gap:7px;margin-top:10px">
              {#each settings.pending as c}
                <div class="row-between tiny">
                  <span>{c.label} · reg {c.reg} → {c.value}</span>
                  <span class={cmdClass(c.status)}>{cmdLabel(c.status)}</span>
                </div>
              {/each}
            </div>
          </div>
        {/if}
      {/if}

    {:else if tab === 'perintah'}
      <div class="row-between" style="margin-bottom:12px">
        <div class="card-sub">50 perintah terakhir. Perintah dikirim ke gateway pada polling berikutnya.</div>
        <button class="btn btn-sm" type="button" on:click={() => load(true)}>
          <Icon name="refresh" size={14} /> Segarkan
        </button>
      </div>

      <div class="card">
        <div class="table-wrap" style="border:0">
          <table class="table">
            <thead>
              <tr><th>Waktu</th><th>Setting</th><th>Register</th><th>Nilai</th><th>Status</th><th>Detail</th></tr>
            </thead>
            <tbody>
              {#each commands as c}
                <tr>
                  <td class="mono tiny">{fmtDateTime(c.createdAt)}</td>
                  <td>{c.label || c.key}</td>
                  <td class="mono">{c.reg}</td>
                  <td class="mono">{c.value}</td>
                  <td><span class={cmdClass(c.status)}>{cmdLabel(c.status)}</span></td>
                  <td class="tiny muted">{c.detail || '—'}</td>
                </tr>
              {:else}
                <tr><td colspan="6" class="muted tiny">Belum ada perintah.</td></tr>
              {/each}
            </tbody>
          </table>
        </div>
      </div>

    {:else if tab === 'info'}
      <div class="split">
        <div class="stack">
          <div class="card card-pad">
            <div class="row-between" style="margin-bottom:14px">
              <div class="card-title">Token gateway</div>
              <span class="badge">X-Device-Token</span>
            </div>

            <div class="card card-pad" style="background:#080e19">
              <div class="mono" style="word-break:break-all;font-size:12.5px;color:#8ef0d4">
                {token || '••••••••••••••••••••' + (device.tokenHint || '')}
              </div>
              <div class="row" style="gap:8px;margin-top:12px">
                {#if !token}
                  <button class="btn btn-sm" type="button" on:click={revealToken} disabled={tokenLoading}>
                    <Icon name="eye" size={14} /> {tokenLoading ? '…' : 'Tampilkan'}
                  </button>
                {:else}
                  <button class="btn btn-sm" type="button" on:click={copyToken}>
                    <Icon name="copy" size={14} /> Salin
                  </button>
                {/if}
                <button class="btn btn-sm btn-danger" type="button" on:click={() => (regenOpen = true)}>
                  <Icon name="refresh" size={14} /> Regenerasi
                </button>
              </div>
            </div>
            <div class="hint" style="margin-top:10px">
              Token disimpan terenkripsi (AES-GCM). Regenerasi akan memutus gateway lama
              sampai firmware diperbarui.
            </div>
          </div>

          <div class="card card-pad">
            <div class="row-between">
              <div class="card-title">Data perangkat</div>
              <button class="btn btn-sm" type="button" on:click={openEdit}>
                <Icon name="edit" size={14} /> Ubah
              </button>
            </div>
            <div class="kv" style="margin-top:14px">
              <dt>ID</dt><dd class="mono">{device.id}</dd>
              <dt>Nama</dt><dd>{device.name}</dd>
              <dt>Serial</dt><dd>{device.serial || '—'}</dd>
              <dt>Lokasi</dt><dd>{device.location || '—'}</dd>
              <dt>Zona waktu</dt><dd>{device.timezone}</dd>
              <dt>Interval polling</dt><dd>{device.pollIntervalSec} detik</dd>
              <dt>Kapasitas</dt><dd>{device.ratedW ? fmtW(device.ratedW) : '—'}</dd>
              <dt>Dibuat</dt><dd>{fmtDateTime(device.createdAt)}</dd>
            </div>
          </div>

          <div class="card card-pad" style="border-color:rgba(255,95,109,.3)">
            <div class="card-title" style="color:#ffb3b9">Zona berbahaya</div>
            <div class="card-sub" style="margin-bottom:12px">
              Menghapus perangkat juga menghapus seluruh reading, energi harian, alarm,
              dan riwayat perintah.
            </div>
            <button class="btn btn-danger" type="button" on:click={() => { deleteText = ''; deleteOpen = true }}>
              <Icon name="trash" size={15} /> Hapus perangkat
            </button>
          </div>
        </div>

        <div class="stack">
          <div class="card card-pad">
            <div class="card-title">Profil register</div>
            <div class="kv" style="margin-top:14px">
              <dt>Key</dt><dd class="mono">{device.profileKey}</dd>
              <dt>Vendor</dt><dd>{device.vendor}</dd>
              <dt>Model</dt><dd>{device.model}</dd>
              <dt>Protokol</dt><dd>{device.protocol || 'modbus-rtu'}</dd>
              <dt>Blok baca</dt><dd>{data.profile?.read?.blocks?.length || 0} blok</dd>
              <dt>Metrik</dt><dd>{data.profile?.metrics?.length || 0}</dd>
              <dt>Setting</dt><dd>{data.profile?.writable?.length || 0}</dd>
            </div>
            {#if data.profile?.read?.blocks?.length}
              <div class="table-wrap" style="margin-top:14px">
                <table class="table">
                  <thead><tr><th>FC</th><th>Mulai</th><th>Jumlah</th><th>Target</th></tr></thead>
                  <tbody>
                    {#each data.profile.read.blocks as b}
                      <tr><td class="mono">{b.fc}</td><td class="mono">{b.start}</td><td class="mono">{b.count}</td><td>{b.target || (b.fc === 4 ? 'input' : 'holding')}</td></tr>
                    {/each}
                  </tbody>
                </table>
              </div>
            {/if}
            <a class="btn btn-sm" style="margin-top:12px" href="#/profiles">
              <Icon name="chart" size={14} /> Lihat semua profil
            </a>
          </div>

          {#if latest?.data && Object.keys(latest.data).length}
            <div class="card card-pad">
              <div class="card-title">Field terdekode</div>
              <div class="card-sub" style="margin-bottom:10px">Nilai mentah yang dipetakan profil pada pembacaan terakhir.</div>
              <div class="stack" style="gap:6px;max-height:340px;overflow:auto">
                {#each Object.entries(latest.data) as [k, v]}
                  <div class="row-between tiny">
                    <span class="mono muted">{k}</span>
                    <span class="mono">{typeof v === 'number' ? v.toLocaleString('id-ID', { maximumFractionDigits: 3 }) : v}</span>
                  </div>
                {/each}
              </div>
            </div>
          {/if}
        </div>
      </div>
    {/if}
  {/if}
</div>

{#if dangerSpec}
  <Modal title="Konfirmasi setting berisiko" subtitle={dangerSpec.label} onClose={() => (dangerSpec = null)}>
    <div class="stack">
      <div class="card card-pad" style="background:rgba(255,95,109,.08);border-color:rgba(255,95,109,.3)">
        <div class="tiny" style="color:#ffb3b9;line-height:1.6">
          {dangerSpec.dangerNote || 'Perubahan setting ini dapat memengaruhi operasi inverter secara langsung.'}
        </div>
      </div>
      <div class="kv">
        <dt>Setting</dt><dd>{dangerSpec.label}</dd>
        <dt>Register</dt><dd class="mono">{dangerSpec.reg}</dd>
        <dt>Nilai baru</dt><dd class="mono">{String(dangerValue)}</dd>
      </div>
      <div class="hint">Nilai akan diverifikasi ulang oleh gateway setelah ditulis (read-back).</div>
    </div>
    <div slot="footer">
      <button class="btn" type="button" on:click={() => (dangerSpec = null)}>Batal</button>
      <button class="btn btn-danger" type="button" on:click={confirmDangerApply} disabled={savingKey !== ''}>
        {savingKey ? 'Mengirim…' : 'Kirim meski berisiko'}
      </button>
    </div>
  </Modal>
{/if}

{#if regenOpen}
  <Modal title="Regenerasi token?" subtitle={device?.name} onClose={() => (regenOpen = false)}>
    <p class="tiny muted" style="line-height:1.7">
      Token lama langsung tidak berlaku. Gateway akan mendapat HTTP 401 sampai
      <code>config.json</code> diperbarui dengan token baru.
    </p>
    <div slot="footer">
      <button class="btn" type="button" on:click={() => (regenOpen = false)}>Batal</button>
      <button class="btn btn-danger" type="button" on:click={regenerate} disabled={regenBusy}>
        {regenBusy ? 'Membuat…' : 'Regenerasi token'}
      </button>
    </div>
  </Modal>
{/if}

{#if editOpen}
  <Modal title="Ubah perangkat" subtitle={device?.name} onClose={() => (editOpen = false)}>
    <div class="stack">
      {#if editError}<div class="login-error">{editError}</div>{/if}
      <div class="form-grid">
        <div class="field full">
          <label class="label" for="e-name">Nama</label>
          <input id="e-name" class="input" bind:value={editForm.name} />
        </div>
        <div class="field">
          <label class="label" for="e-serial">Serial</label>
          <input id="e-serial" class="input" bind:value={editForm.serial} />
        </div>
        <div class="field">
          <label class="label" for="e-loc">Lokasi</label>
          <input id="e-loc" class="input" bind:value={editForm.location} />
        </div>
        <div class="field">
          <label class="label" for="e-tz">Zona waktu</label>
          <select id="e-tz" class="select" bind:value={editForm.timezone}>
            <option value="Asia/Jakarta">WIB — Asia/Jakarta</option>
            <option value="Asia/Makassar">WITA — Asia/Makassar</option>
            <option value="Asia/Jayapura">WIT — Asia/Jayapura</option>
            <option value="Asia/Singapore">Asia/Singapore</option>
            <option value="UTC">UTC</option>
          </select>
        </div>
        <div class="field">
          <label class="label" for="e-int">Interval polling (detik)</label>
          <input id="e-int" class="input" type="number" min="2" max="3600" bind:value={editForm.pollIntervalSec} />
        </div>
        <div class="field">
          <label class="label" for="e-rated">Kapasitas (W)</label>
          <input id="e-rated" class="input" type="number" min="0" step="100" bind:value={editForm.ratedW} />
        </div>
        <div class="field">
          <label class="label" for="e-tariff">Tarif listrik (Rp/kWh)</label>
          <input id="e-tariff" class="input" type="number" min="0" step="any" bind:value={editForm.tariffPerKwh} />
          <div class="hint">Dipakai untuk estimasi biaya &amp; hemat di Perbandingan.</div>
        </div>
        <div class="field">
          <label class="label" for="e-export">Tarif ekspor (Rp/kWh)</label>
          <input id="e-export" class="input" type="number" min="0" step="any" bind:value={editForm.exportTariffPerKwh} />
          <div class="hint">Nilai yang dibayar untuk listrik yang diekspor ke grid.</div>
        </div>
      </div>
    </div>
    <div slot="footer">
      <button class="btn" type="button" on:click={() => (editOpen = false)}>Batal</button>
      <button class="btn btn-primary" type="button" on:click={saveEdit} disabled={editSaving}>
        {editSaving ? 'Menyimpan…' : 'Simpan'}
      </button>
    </div>
  </Modal>
{/if}

{#if deleteOpen}
  <Modal title="Hapus perangkat?" subtitle="Tindakan ini tidak dapat dibatalkan." onClose={() => (deleteOpen = false)}>
    <div class="stack">
      <p class="tiny muted" style="line-height:1.6">
        Semua data historis perangkat ini akan hilang. Ketik
        <strong style="color:var(--text)">{device?.name}</strong> untuk mengonfirmasi.
      </p>
      <input class="input" bind:value={deleteText} placeholder={device?.name} />
    </div>
    <div slot="footer">
      <button class="btn" type="button" on:click={() => (deleteOpen = false)}>Batal</button>
      <button
        class="btn btn-danger"
        type="button"
        disabled={deleteBusy || deleteText.trim() !== device?.name}
        on:click={doDelete}
      >
        {deleteBusy ? 'Menghapus…' : 'Hapus permanen'}
      </button>
    </div>
  </Modal>
{/if}
