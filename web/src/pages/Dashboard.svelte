<script lang="ts">
  import { onMount } from 'svelte'
  import DeviceCard from '../components/DeviceCard.svelte'
  import EnergyFlow from '../components/EnergyFlow.svelte'
  import Icon from '../components/Icon.svelte'
  import { api } from '../lib/api'
  import { lastEvent } from '../lib/stores'
  import type { OverviewData } from '../lib/types'
  import { fmtDateTime, fmtKwh, fmtPct, fmtW, timeAgo } from '../lib/utils'

  let data: OverviewData | null = null
  let loading = true
  let error = ''
  let reloadTimer: ReturnType<typeof setTimeout> | null = null

  async function load(silent = false) {
    if (!silent) loading = true
    try {
      data = await api.overview()
      error = ''
    } catch (e) {
      error = e instanceof Error ? e.message : 'Gagal memuat data.'
    } finally {
      loading = false
    }
  }

  onMount(() => {
    load()
    return () => {
      if (reloadTimer) clearTimeout(reloadTimer)
    }
  })

  $: if ($lastEvent) {
    if ($lastEvent.type === 'reading' || $lastEvent.type === 'alert') {
      if (reloadTimer) clearTimeout(reloadTimer)
      reloadTimer = setTimeout(() => load(true), 900)
    }
  }

  $: devices = data?.devices || []
  $: totals = data?.totals || {}
  $: battW = devices.reduce((a, d) => a + (d.latest?.battW || 0), 0)
  $: temps = devices
    .map((d) => d.latest?.tempC)
    .filter((v): v is number => typeof v === 'number' && isFinite(v))
  $: avgTemp = temps.length ? temps.reduce((a, b) => a + b, 0) / temps.length : 0
  $: newestTs = devices.reduce<string | null>((acc, d) => {
    const ts = d.latest?.ts
    return ts && (!acc || ts > acc) ? ts : acc
  }, null)
</script>

<div class="page">
  <div class="page-head">
    <div>
      <h1 class="page-title">Ringkasan sistem</h1>
      <p class="page-sub">
        {data ? `${data.devicesOnline} dari ${data.devicesTotal} perangkat online` : 'Memuat…'}
        {#if data}· diperbarui {fmtDateTime(data.serverTime)}{/if}
      </p>
    </div>
    <div class="page-actions">
      <button class="btn btn-sm" type="button" on:click={() => load()} disabled={loading}>
        <Icon name="refresh" size={14} /> Segarkan
      </button>
      <a class="btn btn-primary btn-sm" href="#/devices">
        <Icon name="plus" size={14} /> Tambah perangkat
      </a>
    </div>
  </div>

  {#if error}
    <div class="card card-pad" style="border-color:rgba(255,95,109,.35);color:#ffb3b9;margin-bottom:16px">
      {error}
    </div>
  {/if}

  {#if loading && !data}
    <div class="grid grid-4" style="margin-bottom:16px">
      {#each [1, 2, 3, 4] as i}
        <div class="skeleton" style="height:110px"></div>
      {/each}
    </div>
  {:else if data}
    <div class="grid grid-4" style="margin-bottom:16px">
      <div class="stat" style="--glow:rgba(56,224,176,.18)">
        <div class="stat-top">
          <span class="stat-icon"><Icon name="sun" size={16} /></span> Produksi PV
        </div>
        <div class="stat-value" style="color:#6ff2cf">{fmtW(totals.pvW)}</div>
        <div class="stat-foot">Hari ini {fmtKwh(totals.pvTodayKwh)}</div>
      </div>

      <div class="stat" style="--glow:rgba(90,168,255,.18)">
        <div class="stat-top">
          <span class="stat-icon" style="color:var(--accent-2)"><Icon name="activity" size={16} /></span>
          Beban
        </div>
        <div class="stat-value" style="color:#9ac8ff">{fmtW(totals.loadW)}</div>
        <div class="stat-foot">Hari ini {fmtKwh(totals.loadTodayKwh)}</div>
      </div>

      <div class="stat" style="--glow:rgba(167,139,250,.18)">
        <div class="stat-top">
          <span class="stat-icon" style="color:var(--accent-3)"><Icon name="battery" size={16} /></span>
          Baterai
        </div>
        <div class="stat-value" style="color:#c4b5fd">{fmtPct(totals.soc)}</div>
        <div class="stat-foot">
          {fmtW(battW)} · {battW > 25 ? 'discharge' : battW < -25 ? 'charge' : 'idle'}
        </div>
      </div>

      <div class="stat" style="--glow:rgba(255,179,71,.16)">
        <div class="stat-top">
          <span class="stat-icon" style="color:var(--warn)"><Icon name="plug" size={16} /></span>
          Grid
        </div>
        <div class="stat-value" style="color:#ffd08a">{fmtW(totals.gridW)}</div>
        <div class="stat-foot">
          Impor {fmtKwh(totals.gridImportTodayKwh)} · Ekspor {fmtKwh(totals.gridExportTodayKwh)}
        </div>
      </div>
    </div>

    <div style="margin-bottom:16px">
      <EnergyFlow
        pvW={totals.pvW}
        loadW={totals.loadW}
        battW={battW}
        soc={totals.soc}
        gridW={totals.gridW}
        latestTs={newestTs}
      />
    </div>

    <div class="grid grid-3" style="margin-bottom:16px">
      <div class="card card-pad">
        <div class="card-title">Neraca energi hari ini</div>
        <div class="grid grid-2" style="margin-top:14px;gap:10px">
          <div class="mini-metric">
            <div class="mini-label">PV</div>
            <div class="mini-value" style="color:var(--accent)">{fmtKwh(totals.pvTodayKwh)}</div>
          </div>
          <div class="mini-metric">
            <div class="mini-label">Beban</div>
            <div class="mini-value" style="color:var(--accent-2)">{fmtKwh(totals.loadTodayKwh)}</div>
          </div>
          <div class="mini-metric">
            <div class="mini-label">Charge</div>
            <div class="mini-value">{fmtKwh(totals.battChargeTodayKwh)}</div>
          </div>
          <div class="mini-metric">
            <div class="mini-label">Discharge</div>
            <div class="mini-value">{fmtKwh(totals.battDischargeTodayKwh)}</div>
          </div>
        </div>
      </div>

      <div class="card card-pad">
        <div class="card-title">Kesehatan sistem</div>
        <div class="kv" style="margin-top:14px">
          <dt>Perangkat online</dt>
          <dd>{data.devicesOnline} / {data.devicesTotal}</dd>
          <dt>Rata-rata SOC</dt>
          <dd>{fmtPct(totals.soc)}</dd>
          <dt>Rata-rata suhu</dt>
          <dd>{avgTemp ? avgTemp.toFixed(1) + ' °C' : '—'}</dd>
          <dt>Alarm belum dibaca</dt>
          <dd>{data.alerts.filter((a) => !a.readAt).length}</dd>
        </div>
      </div>

      <div class="card card-pad">
        <div class="row-between">
          <div class="card-title">Alarm terbaru</div>
          <a class="tiny" href="#/alerts" style="color:var(--accent)">Semua</a>
        </div>
        {#if data.alerts.length === 0}
          <div class="empty" style="padding:22px 0 8px">
            <div class="tiny">Tidak ada alarm aktif.</div>
          </div>
        {:else}
          <div class="stack" style="gap:9px;margin-top:12px">
            {#each data.alerts.slice(0, 4) as a}
              <div class="row" style="align-items:flex-start;gap:8px">
                <span
                  class="live-dot"
                  style={`margin-top:5px;background:${
                    a.severity === 'critical' ? 'var(--danger)' : 'var(--warn)'
                  };box-shadow:none;animation:none`}
                ></span>
                <div style="min-width:0">
                  <div class="tiny" style="font-weight:600">{a.message}</div>
                  <div class="tiny muted">{a.deviceName} · {timeAgo(a.ts)}</div>
                </div>
              </div>
            {/each}
          </div>
        {/if}
      </div>
    </div>

    <div class="row-between" style="margin-bottom:12px">
      <div>
        <div class="card-title" style="font-size:15px">Perangkat</div>
        <div class="card-sub">Klik kartu untuk membuka detail dan telemetri.</div>
      </div>
      <a class="btn btn-sm" href="#/devices"><Icon name="cpu" size={14} /> Kelola</a>
    </div>

    {#if devices.length === 0}
      <div class="card empty">
        <div class="empty-icon"><Icon name="cpu" size={23} /></div>
        <div style="font-weight:700;margin-bottom:5px">Belum ada perangkat</div>
        <p class="muted tiny" style="max-width:42ch;margin:0 auto 16px">
          Tambahkan inverter, pilih profil register, lalu salin token ke firmware ESP32.
        </p>
        <a class="btn btn-primary btn-sm" href="#/devices"><Icon name="plus" size={14} /> Tambah perangkat</a>
      </div>
    {:else}
      <div class="grid grid-3">
        {#each devices as d (d.id)}
          <DeviceCard device={d} />
        {/each}
      </div>
    {/if}
  {:else}
    <div class="card empty">Belum ada data.</div>
  {/if}
</div>
