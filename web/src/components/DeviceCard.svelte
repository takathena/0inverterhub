<script lang="ts">
  import type { Device } from '../lib/types'
  import {
    batteryLabel,
    fmtKwh,
    fmtPct,
    fmtTemp,
    fmtW,
    statusClass,
    statusLabel,
    timeAgo,
  } from '../lib/utils'
  import Icon from './Icon.svelte'

  export let device: Device
  export let showToday = true

  $: latest = device.latest
  $: today = device.today
  $: soc = latest?.soc ?? 0
</script>

<a class="card device-card" href={`#/devices/${device.id}`}>
  <div class="head">
    <div class="device-avatar"><Icon name="cpu" size={20} /></div>
    <div style="min-width:0;flex:1">
      <div class="device-name">{device.name}</div>
      <div class="device-model">
        {device.vendor} {device.model}
        {#if device.location} · {device.location}{/if}
      </div>
    </div>
    <span class={statusClass(device.status)}>{statusLabel(device.status)}</span>
  </div>

  <div class="row-between" style="padding:11px 16px 0;gap:8px">
    <span class="tiny muted">Terakhir: {timeAgo(device.lastSeenAt)}</span>
    <span class="tiny mono muted">{device.tokenHint ? '••••' + device.tokenHint : ''}</span>
  </div>

  <div class="device-metrics">
    <div class="mini-metric">
      <div class="mini-label">PV</div>
      <div class="mini-value" style="color:var(--accent)">{fmtW(latest?.pvW)}</div>
    </div>
    <div class="mini-metric">
      <div class="mini-label">Beban</div>
      <div class="mini-value" style="color:var(--accent-2)">{fmtW(latest?.loadW)}</div>
    </div>
    <div class="mini-metric">
      <div class="mini-label">Baterai</div>
      <div class="mini-value">
        {fmtPct(latest?.soc)}
        <span class="tiny muted" style="font-weight:500">{batteryLabel(latest?.battW)}</span>
      </div>
    </div>
    <div class="mini-metric">
      <div class="mini-label">Grid</div>
      <div class="mini-value">
        {fmtW(latest?.gridW)}
      </div>
    </div>
  </div>

  {#if latest?.roomTempC !== null && latest?.roomTempC !== undefined}
    <div class="row-between" style="padding:0 16px 10px">
      <span class="tiny muted">Suhu ruangan</span>
      <span class="tiny mono" style="color:#f778ba">{fmtTemp(latest.roomTempC)}</span>
    </div>
  {/if}

  {#if device.wifiSsid || device.deviceIp}
    <div class="row-between" style="padding:0 16px 10px">
      <span class="tiny muted">WiFi: {device.wifiSsid || '—'}</span>
      <span class="tiny mono muted">{device.deviceIp || ''}</span>
    </div>
  {/if}

  {#if showToday && today}
    <div class="row-between" style="padding:0 16px 14px;border-top:1px solid var(--line-soft);padding-top:10px">
      <span class="tiny muted">Energi hari ini</span>
      <span class="tiny mono" style="color:#8ef0d4">{fmtKwh(today.pvKwh)}</span>
    </div>
  {/if}
</a>
