<script lang="ts">
  import { onMount } from 'svelte'
  import Icon from '../components/Icon.svelte'
  import { api } from '../lib/api'
  import { lastEvent, notify, unread } from '../lib/stores'
  import type { Alert } from '../lib/types'
  import { fmtDateTime, severityLabel } from '../lib/utils'

  let alerts: Alert[] = []
  let loading = true
  let error = ''
  let onlyUnread = false
  let busy = false

  async function load() {
    loading = true
    try {
      const r = await api.alerts(100, onlyUnread)
      alerts = r.alerts
      unread.set(r.alerts.filter((a) => !a.readAt).length)
      error = ''
    } catch (e) {
      error = e instanceof Error ? e.message : 'Gagal memuat alarm.'
    } finally {
      loading = false
    }
  }

  onMount(load)

  $: if ($lastEvent) {
    if ($lastEvent.type === 'alert') load()
  }

  async function markRead(a: Alert) {
    if (a.readAt) return
    try {
      await api.readAlert(a.id)
      alerts = alerts.map((x) => (x.id === a.id ? { ...x, readAt: new Date().toISOString() } : x))
      unread.update((n) => Math.max(0, n - 1))
    } catch (e) {
      notify(e instanceof Error ? e.message : 'Gagal menandai alarm.', 'error')
    }
  }

  async function markAll() {
    busy = true
    try {
      const r = await api.readAllAlerts()
      notify(`${r.updated} alarm ditandai sudah dibaca.`, 'success')
      unread.set(0)
      await load()
    } catch (e) {
      notify(e instanceof Error ? e.message : 'Gagal menandai semua alarm.', 'error')
    } finally {
      busy = false
    }
  }

  function severityClass(sev: string): string {
    if (sev === 'critical') return 'badge badge-danger'
    if (sev === 'warning') return 'badge badge-warn'
    return 'badge badge-info'
  }

  function typeLabel(t: string): string {
    switch (t) {
      case 'fault':
        return 'Fault inverter'
      case 'warning':
        return 'Warning inverter'
      case 'low_soc':
        return 'SOC rendah'
      case 'high_temp':
        return 'Suhu tinggi'
      case 'over_load':
        return 'Overload'
      case 'offline':
        return 'Perangkat offline'
      default:
        return t
    }
  }
</script>

<div class="page">
  <div class="page-head">
    <div>
      <h1 class="page-title">Alarm</h1>
      <p class="page-sub">Kejadian penting dari inverter, baterai, dan konektivitas gateway.</p>
    </div>
    <div class="page-actions">
      <button class="btn btn-sm" class:btn-primary={onlyUnread} type="button" on:click={() => { onlyUnread = !onlyUnread; load() }}>
        <Icon name="filter" size={14} /> {onlyUnread ? 'Semua' : 'Belum dibaca'}
      </button>
      <button class="btn btn-sm" type="button" on:click={markAll} disabled={busy || $unread === 0}>
        <Icon name="check" size={14} /> Tandai semua
      </button>
      <button class="btn btn-sm" type="button" on:click={load}>
        <Icon name="refresh" size={14} />
      </button>
    </div>
  </div>

  {#if error}
    <div class="card card-pad" style="border-color:rgba(255,95,109,.35);color:#ffb3b9;margin-bottom:16px">
      {error}
    </div>
  {/if}

  {#if loading && alerts.length === 0}
    <div class="stack">
      {#each [1, 2, 3] as i}
        <div class="skeleton" style="height:78px"></div>
      {/each}
    </div>
  {:else if alerts.length === 0}
    <div class="card empty">
      <div class="empty-icon"><Icon name="shield" size={23} /></div>
      <div style="font-weight:700;margin-bottom:5px">Semua aman</div>
      <p class="muted tiny" style="margin:0">
        {onlyUnread ? 'Tidak ada alarm yang belum dibaca.' : 'Belum ada alarm tercatat.'}
      </p>
    </div>
  {:else}
    <div class="stack" style="gap:9px">
      {#each alerts as a (a.id)}
        <div
          class="card card-pad"
          style={`display:flex;gap:13px;align-items:flex-start;${a.readAt ? 'opacity:.62' : ''}`}
        >
          <div
            class="stat-icon"
            style={`flex:none;color:${
              a.severity === 'critical' ? 'var(--danger)' : a.severity === 'warning' ? 'var(--warn)' : 'var(--accent-2)'
            }`}
          >
            <Icon name={a.severity === 'info' ? 'info' : 'alert'} size={16} />
          </div>
          <div style="flex:1;min-width:0">
            <div class="row wrap" style="gap:7px;margin-bottom:3px">
              <span class={severityClass(a.severity)}>{severityLabel(a.severity)}</span>
              <span class="badge">{typeLabel(a.type)}</span>
              {#if !a.readAt}<span class="live-dot" style="box-shadow:none;animation:none"></span>{/if}
            </div>
            <div style="font-size:13px;font-weight:600;line-height:1.5">{a.message}</div>
            <div class="tiny muted" style="margin-top:4px">
              {a.deviceName || a.deviceId} · {fmtDateTime(a.ts)}
            </div>
          </div>
          {#if !a.readAt}
            <button class="btn btn-sm" type="button" on:click={() => markRead(a)}>
              <Icon name="check" size={13} /> Dibaca
            </button>
          {/if}
        </div>
      {/each}
    </div>
  {/if}
</div>
