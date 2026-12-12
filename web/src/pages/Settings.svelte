<script lang="ts">
  import { onMount } from 'svelte'
  import Icon from '../components/Icon.svelte'
  import { ApiError, api } from '../lib/api'
  import { me, notify } from '../lib/stores'
  import { fmtDateTime, initials } from '../lib/utils'

  let oldPassword = ''
  let newPassword = ''
  let confirmPassword = ''
  let saving = false
  let error = ''
  let health: { ok: boolean; version: string; db: string; uptimeSec: number; events: number } | null = null
  let storage: Awaited<ReturnType<typeof api.storage>> | null = null

  onMount(async () => {
    try {
      health = await api.health()
    } catch {
      health = null
    }
    try {
      storage = await api.storage()
    } catch {
      storage = null
    }
  })

  async function changePassword() {
    error = ''
    if (newPassword.length < 8) {
      error = 'Password baru minimal 8 karakter.'
      return
    }
    if (newPassword !== confirmPassword) {
      error = 'Konfirmasi password tidak cocok.'
      return
    }
    saving = true
    try {
      await api.changePassword(oldPassword, newPassword)
      notify('Password berhasil diperbarui.', 'success')
      oldPassword = ''
      newPassword = ''
      confirmPassword = ''
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Gagal mengubah password.'
    } finally {
      saving = false
    }
  }

  function fmtUptime(sec: number): string {
    if (!sec) return '—'
    const d = Math.floor(sec / 86400)
    const h = Math.floor((sec % 86400) / 3600)
    const m = Math.floor((sec % 3600) / 60)
    if (d) return `${d} hari ${h} jam`
    if (h) return `${h} jam ${m} menit`
    return `${m} menit`
  }

  function fmtBytes(n?: number): string {
    if (n == null) return '—'
    if (n < 1024) return `${n} B`
    const kb = n / 1024
    if (kb < 1024) return `${kb.toFixed(1)} KB`
    const mb = kb / 1024
    if (mb < 1024) return `${mb.toFixed(1)} MB`
    return `${(mb / 1024).toFixed(2)} GB`
  }

  function fmtNum(n?: number): string {
    return n == null ? '—' : n.toLocaleString('id-ID')
  }
</script>

<div class="page">
  <div class="page-head">
    <div>
      <h1 class="page-title">Pengaturan</h1>
      <p class="page-sub">Akun, keamanan, dan informasi instalasi.</p>
    </div>
  </div>

  <div class="split">
    <div class="stack">
      <div class="card card-pad">
        <div class="card-title">Akun</div>
        <div class="row" style="gap:14px;margin-top:16px">
          <div class="avatar" style="width:54px;height:54px;border-radius:15px;font-size:17px">
            {initials($me?.name || '?')}
          </div>
          <div>
            <div style="font-size:16px;font-weight:750">{$me?.name}</div>
            <div class="tiny muted">{$me?.email}</div>
            <div class="row" style="gap:6px;margin-top:6px">
              <span class="badge badge-ok">{$me?.role}</span>
              <span class="badge">ID {$me?.id?.slice(0, 8)}</span>
            </div>
          </div>
        </div>
      </div>

      <div class="card card-pad">
        <div class="card-title">Ubah password</div>
        <div class="card-sub" style="margin-bottom:15px">
          Semua sesi lain akan dikeluarkan setelah password diganti.
        </div>

        <form on:submit|preventDefault={changePassword}>
          <div class="stack">
            {#if error}<div class="login-error">{error}</div>{/if}
            <div class="field">
              <label class="label" for="old-pass">Password lama</label>
              <input id="old-pass" class="input" type="password" autocomplete="current-password" bind:value={oldPassword} required />
            </div>
            <div class="form-grid">
              <div class="field">
                <label class="label" for="new-pass">Password baru</label>
                <input id="new-pass" class="input" type="password" autocomplete="new-password" bind:value={newPassword} required />
              </div>
              <div class="field">
                <label class="label" for="conf-pass">Ulangi password baru</label>
                <input id="conf-pass" class="input" type="password" autocomplete="new-password" bind:value={confirmPassword} required />
              </div>
            </div>
            <div>
              <button class="btn btn-primary" type="submit" disabled={saving}>
                <Icon name="save" size={15} /> {saving ? 'Menyimpan…' : 'Perbarui password'}
              </button>
            </div>
          </div>
        </form>
      </div>
    </div>

    <div class="stack">
      <div class="card card-pad">
        <div class="card-title">Status server</div>
        <div class="kv" style="margin-top:14px">
          <dt>Status</dt>
          <dd>
            {#if health}
              <span class="badge" class:badge-ok={health.ok} class:badge-danger={!health.ok}>
                {health.ok ? 'Sehat' : 'Bermasalah'}
              </span>
            {:else}
              <span class="badge badge-muted">tidak diketahui</span>
            {/if}
          </dd>
          <dt>Database</dt>
          <dd>{health?.db || '—'}</dd>
          <dt>Versi</dt>
          <dd class="mono">{health?.version || '0.1.0'}</dd>
          <dt>Uptime</dt>
          <dd>{health ? fmtUptime(health.uptimeSec) : '—'}</dd>
          <dt>Koneksi SSE</dt>
          <dd>{health?.events ?? 0}</dd>
        </div>
      </div>

      <div class="card card-pad">
        <div class="card-title">Penyimpanan data</div>
        <div class="kv" style="margin-top:14px">
          <dt>Retensi data mentah</dt>
          <dd>{storage?.retentionDays ? `${storage.retentionDays} hari` : 'selamanya'}</dd>
          <dt>Retensi per jam</dt>
          <dd>{storage?.hourlyRetentionDays ? `${storage.hourlyRetentionDays} hari` : 'selamanya'}</dd>
          <dt>Baris readings</dt>
          <dd>{fmtNum(storage?.readings)}</dd>
          <dt>Ukuran tabel readings</dt>
          <dd>{fmtBytes(storage?.readingsBytes)}</dd>
          <dt>Baris per jam</dt>
          <dd>{fmtNum(storage?.hourlyRows)} · {fmtBytes(storage?.hourlyBytes)}</dd>
          <dt>Ukuran database</dt>
          <dd>{fmtBytes(storage?.dbBytes)}</dd>
          <dt>Data tertua</dt>
          <dd>{storage?.oldestReading ? fmtDateTime(storage.oldestReading) : '—'}</dd>
          <dt>Agregat harian</dt>
          <dd>{fmtNum(storage?.dailyRows)} baris (selamanya)</dd>
        </div>
        <p class="tiny muted" style="line-height:1.6;margin-top:10px">
          Data mentah hanya disimpan beberapa hari, lalu diringkas per jam dan
          per hari. Ringkasan harian tetap disimpan selamanya untuk grafik
          1 tahun dan perbandingan. Penghapusan lama berjalan sekali sehari
          setelah ringkasan dipastikan lengkap.
        </p>
      </div>

      <div class="card card-pad">
        <div class="card-title">Tentang InverterHub</div>
        <p class="tiny muted" style="line-height:1.7;margin-top:10px">
          Monitoring inverter multi-merk dengan gateway ESP32 + MAX485. Profil register
          dapat ditambah tanpa mengubah firmware. Data disimpan di PostgreSQL dengan
          integrasi energi harian dan aliran realtime via Server-Sent Events.
        </p>
        <div class="divider"></div>
        <div class="row wrap" style="gap:6px">
          <span class="badge">PostgreSQL 16</span>
          <span class="badge">Go</span>
          <span class="badge">Svelte + Vite</span>
          <span class="badge">Modbus RTU</span>
        </div>
      </div>

      <div class="card card-pad">
        <div class="card-title">Pintasan</div>
        <div class="stack" style="gap:8px;margin-top:12px">
          <a class="btn btn-sm" href="#/devices"><Icon name="cpu" size={14} /> Kelola perangkat</a>
          <a class="btn btn-sm" href="#/compare"><Icon name="activity" size={14} /> Perbandingan</a>
          <a class="btn btn-sm" href="#/profiles"><Icon name="chart" size={14} /> Profil inverter</a>
          <a class="btn btn-sm" href="/api/health" target="_blank" rel="noreferrer">
            <Icon name="activity" size={14} /> Health check API
          </a>
        </div>
      </div>
    </div>
  </div>
</div>
