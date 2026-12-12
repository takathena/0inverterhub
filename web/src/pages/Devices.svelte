<script lang="ts">
  import { onMount } from 'svelte'
  import DeviceCard from '../components/DeviceCard.svelte'
  import Icon from '../components/Icon.svelte'
  import Modal from '../components/Modal.svelte'
  import { ApiError, api } from '../lib/api'
  import { lastEvent, notify } from '../lib/stores'
  import type { Device, ProfileSummary } from '../lib/types'

  let devices: Device[] = []
  let profiles: ProfileSummary[] = []
  let loading = true
  let error = ''
  let query = ''
  let addOpen = false
  let saving = false
  let formError = ''
  let created: { device: Device; token: string } | null = null
  let copied = false

  let form = {
    name: '',
    profileKey: '',
    serial: '',
    location: '',
    timezone: 'Asia/Jakarta',
    pollIntervalSec: 30,
    ratedW: 0,
    tariffPerKwh: 0,
    exportTariffPerKwh: 0,
  }

  async function load(silent = false) {
    if (!silent) loading = true
    try {
      const [d, p] = await Promise.all([api.devices(), api.profiles()])
      devices = d.devices
      profiles = p.profiles
      if (!form.profileKey && profiles.length) {
        form.profileKey = profiles.find((x) => x.builtin)?.key || profiles[0].key
      }
      error = ''
    } catch (e) {
      error = e instanceof Error ? e.message : 'Gagal memuat perangkat.'
    } finally {
      loading = false
    }
  }

  onMount(() => {
    load()
    return () => {}
  })

  $: if ($lastEvent) {
    if ($lastEvent.type === 'reading' || $lastEvent.type === 'alert') {
      load(true)
    }
  }

  $: filtered = devices.filter((d) => {
    const q = query.trim().toLowerCase()
    if (!q) return true
    return [d.name, d.serial, d.location, d.vendor, d.model, d.profileKey]
      .join(' ')
      .toLowerCase()
      .includes(q)
  })

  $: online = devices.filter((d) => d.status === 'online').length

  async function createDevice() {
    formError = ''
    if (!form.name.trim()) {
      formError = 'Nama perangkat wajib diisi.'
      return
    }
    if (!form.profileKey) {
      formError = 'Pilih profil inverter.'
      return
    }
    saving = true
    try {
      const res = await api.createDevice({
        name: form.name.trim(),
        profileKey: form.profileKey,
        serial: form.serial.trim(),
        location: form.location.trim(),
        timezone: form.timezone,
        pollIntervalSec: Number(form.pollIntervalSec) || 30,
        ratedW: Number(form.ratedW) || 0,
        tariffPerKwh: Number(form.tariffPerKwh) || 0,
        exportTariffPerKwh: Number(form.exportTariffPerKwh) || 0,
      })
      created = { device: res.device, token: res.token }
      addOpen = false
      notify('Perangkat berhasil ditambahkan.', 'success')
      form = {
        name: '',
        profileKey: form.profileKey,
        serial: '',
        location: '',
        timezone: 'Asia/Jakarta',
        pollIntervalSec: 30,
        ratedW: 0,
        tariffPerKwh: 0,
        exportTariffPerKwh: 0,
      }
      await load(true)
    } catch (e) {
      formError = e instanceof ApiError ? e.message : 'Gagal menyimpan perangkat.'
    } finally {
      saving = false
    }
  }

  async function copyToken() {
    if (!created) return
    try {
      await navigator.clipboard.writeText(created.token)
      copied = true
      notify('Token disalin ke clipboard.', 'success')
      setTimeout(() => (copied = false), 2500)
    } catch {
      notify('Clipboard tidak tersedia. Salin manual.', 'warning')
    }
  }
</script>

<div class="page">
  <div class="page-head">
    <div>
      <h1 class="page-title">Perangkat</h1>
      <p class="page-sub">
        {devices.length} perangkat · {online} online ·
        {devices.length - online} offline
      </p>
    </div>
    <div class="page-actions">
      <button class="btn btn-sm" type="button" on:click={() => load()}>
        <Icon name="refresh" size={14} /> Segarkan
      </button>
      <button class="btn btn-primary btn-sm" type="button" on:click={() => (addOpen = true)}>
        <Icon name="plus" size={14} /> Tambah perangkat
      </button>
    </div>
  </div>

  {#if error}
    <div class="card card-pad" style="border-color:rgba(255,95,109,.35);color:#ffb3b9;margin-bottom:16px">
      {error}
    </div>
  {/if}

  <div class="row wrap" style="margin-bottom:16px;gap:10px">
    <div style="position:relative;flex:1;min-width:220px;max-width:380px">
      <span style="position:absolute;left:11px;top:10px;color:var(--muted-2)">
        <Icon name="search" size={15} />
      </span>
      <input
        class="input"
        style="padding-left:34px"
        placeholder="Cari nama, seri, lokasi, model…"
        bind:value={query}
      />
    </div>
    <span class="badge badge-info">{profiles.length} profil tersedia</span>
  </div>

  {#if loading && devices.length === 0}
    <div class="grid grid-3">
      {#each [1, 2, 3] as i}
        <div class="skeleton" style="height:250px"></div>
      {/each}
    </div>
  {:else if filtered.length === 0}
    <div class="card empty">
      <div class="empty-icon"><Icon name="cpu" size={23} /></div>
      <div style="font-weight:700;margin-bottom:5px">
        {devices.length ? 'Tidak ada hasil' : 'Belum ada perangkat'}
      </div>
      <p class="muted tiny" style="max-width:44ch;margin:0 auto 16px">
        {devices.length
          ? 'Coba kata kunci lain.'
          : 'Tambahkan inverter pertama Anda dan hubungkan gateway ESP32.'}
      </p>
      {#if !devices.length}
        <button class="btn btn-primary btn-sm" type="button" on:click={() => (addOpen = true)}>
          <Icon name="plus" size={14} /> Tambah perangkat
        </button>
      {/if}
    </div>
  {:else}
    <div class="grid grid-3">
      {#each filtered as d (d.id)}
        <DeviceCard device={d} />
      {/each}
    </div>
  {/if}
</div>

{#if addOpen}
  <Modal title="Tambah perangkat" subtitle="Daftarkan inverter dan pilih profil register." onClose={() => (addOpen = false)}>
    <div class="stack">
      {#if formError}
        <div class="login-error">{formError}</div>
      {/if}

      <div class="form-grid">
        <div class="field full">
          <label class="label" for="dev-name">Nama perangkat</label>
          <input id="dev-name" class="input" bind:value={form.name} placeholder="Inverter rumah — atap timur" />
        </div>

        <div class="field full">
          <label class="label" for="dev-profile">Profil inverter</label>
          <select id="dev-profile" class="select" bind:value={form.profileKey}>
            {#each profiles as p}
              <option value={p.key}>
                {p.vendor} {p.model} · {p.metricCount} metrik{p.builtin ? ' · bawaan' : ''}
              </option>
            {/each}
          </select>
          <div class="hint">Profil menentukan blok register yang dibaca firmware. Impor profil baru di menu Profil Inverter.</div>
        </div>

        <div class="field">
          <label class="label" for="dev-serial">Nomor seri (opsional)</label>
          <input id="dev-serial" class="input" bind:value={form.serial} placeholder="SPF5000-xxxx" />
        </div>

        <div class="field">
          <label class="label" for="dev-loc">Lokasi (opsional)</label>
          <input id="dev-loc" class="input" bind:value={form.location} placeholder="Garasi" />
        </div>

        <div class="field">
          <label class="label" for="dev-tz">Zona waktu</label>
          <select id="dev-tz" class="select" bind:value={form.timezone}>
            <option value="Asia/Jakarta">WIB — Asia/Jakarta</option>
            <option value="Asia/Makassar">WITA — Asia/Makassar</option>
            <option value="Asia/Jayapura">WIT — Asia/Jayapura</option>
            <option value="Asia/Singapore">Asia/Singapore</option>
            <option value="UTC">UTC</option>
          </select>
        </div>

        <div class="field">
          <label class="label" for="dev-interval">Interval polling (detik)</label>
          <input id="dev-interval" class="input" type="number" min="2" max="3600" bind:value={form.pollIntervalSec} />
        </div>

        <div class="field">
          <label class="label" for="dev-rated">Kapasitas (W, opsional)</label>
          <input id="dev-rated" class="input" type="number" min="0" step="100" bind:value={form.ratedW} placeholder="5000" />
          <div class="hint">Kosongkan untuk memakai nilai dari profil. Dipakai sebagai ambang overload.</div>
        </div>

        <div class="field">
          <label class="label" for="dev-tariff">Tarif listrik (Rp/kWh)</label>
          <input id="dev-tariff" class="input" type="number" min="0" step="any" bind:value={form.tariffPerKwh} placeholder="1444,7" />
          <div class="hint">Estimasi biaya di halaman Perbandingan.</div>
        </div>

        <div class="field">
          <label class="label" for="dev-export">Tarif ekspor (Rp/kWh)</label>
          <input id="dev-export" class="input" type="number" min="0" step="any" bind:value={form.exportTariffPerKwh} placeholder="0" />
        </div>
      </div>
    </div>

    <div slot="footer">
      <button class="btn" type="button" on:click={() => (addOpen = false)}>Batal</button>
      <button class="btn btn-primary" type="button" on:click={createDevice} disabled={saving}>
        {saving ? 'Menyimpan…' : 'Tambah perangkat'}
      </button>
    </div>
  </Modal>
{/if}

{#if created}
  <Modal title="Token perangkat" subtitle="Tempelkan token ini ke config.json firmware ESP32." onClose={() => (created = null)}>
    <div class="stack">
      <div
        class="card card-pad"
        style="background:rgba(56,224,176,.06);border-color:rgba(56,224,176,.3)"
      >
        <div class="tiny muted" style="margin-bottom:6px">X-Device-Token</div>
        <div class="mono" style="word-break:break-all;font-size:13px;color:#8ef0d4">{created.token}</div>
        <button class="btn btn-sm" style="margin-top:12px" type="button" on:click={copyToken}>
          <Icon name={copied ? 'check' : 'copy'} size={14} /> {copied ? 'Tersalin' : 'Salin token'}
        </button>
      </div>

      <div class="kv">
        <dt>Perangkat</dt>
        <dd>{created.device.name}</dd>
        <dt>Profil</dt>
        <dd>{created.device.vendor} {created.device.model}</dd>
        <dt>Zona waktu</dt>
        <dd>{created.device.timezone}</dd>
      </div>

      <div class="hint">
        Token disimpan terenkripsi dan masih dapat dilihat lagi dari halaman detail
        perangkat. Bila token bocor, regenerasi dari menu Detail → Info.
      </div>
    </div>

    <div slot="footer">
      <button class="btn btn-primary" type="button" on:click={() => (created = null)}>Selesai</button>
    </div>
  </Modal>
{/if}
