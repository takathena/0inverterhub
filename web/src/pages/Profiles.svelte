<script lang="ts">
  import { onMount } from 'svelte'
  import Icon from '../components/Icon.svelte'
  import Modal from '../components/Modal.svelte'
  import { ApiError, api } from '../lib/api'
  import { notify } from '../lib/stores'
  import type { ProfileSummary } from '../lib/types'

  let profiles: ProfileSummary[] = []
  let loading = true
  let error = ''
  let query = ''

  let detailKey = ''
  let detailDoc = ''
  let detailBuiltin = false
  let detailLoading = false

  let importOpen = false
  let importText = ''
  let importError = ''
  let importing = false

  let deleteTarget: ProfileSummary | null = null
  let deleting = false

  const sample = `{
  "key": "contoh-inverter-3kw",
  "vendor": "Contoh",
  "model": "Hybrid 3kW",
  "protocol": "modbus-rtu",
  "baudrate": 9600,
  "parity": "none",
  "stopBits": 1,
  "ratedW": 3000,
  "description": "Contoh profil inverter hybrid 3 kW.",
  "read": {
    "blocks": [
      { "fc": 4, "start": 0, "count": 40, "target": "input" },
      { "fc": 3, "start": 0, "count": 40, "target": "holding" }
    ]
  },
  "decoder": {
    "input": [
      { "i": 0, "k": "status", "t": "u16" },
      { "i": 1, "k": "pv_v", "t": "u16", "s": 0.1 },
      { "i": 2, "k": "pv_w", "t": "u16" }
    ]
  },
  "canonical": {
    "pv_w": { "field": "pv_w" },
    "load_w": { "field": "load_w" },
    "batt_w": { "field": "batt_w" },
    "soc": { "field": "soc" }
  },
  "writable": [
    {
      "id": "output_source",
      "label": "Sumber output",
      "reg": 1,
      "type": "options",
      "options": ["Utility", "Solar", "Battery"]
    }
  ]
}`

  async function load() {
    loading = true
    try {
      const r = await api.profiles()
      profiles = r.profiles
      error = ''
    } catch (e) {
      error = e instanceof Error ? e.message : 'Gagal memuat profil.'
    } finally {
      loading = false
    }
  }

  onMount(load)

  $: filtered = profiles.filter((p) => {
    const q = query.trim().toLowerCase()
    if (!q) return true
    return [p.key, p.vendor, p.model, p.description, ...(p.tags || [])]
      .join(' ')
      .toLowerCase()
      .includes(q)
  })

  async function openDetail(p: ProfileSummary) {
    detailKey = p.key
    detailBuiltin = p.builtin
    detailDoc = ''
    detailLoading = true
    try {
      const r = await api.profile(p.key)
      detailDoc = JSON.stringify(r.profile, null, 2)
      detailBuiltin = r.builtin
    } catch (e) {
      notify(e instanceof Error ? e.message : 'Gagal memuat profil.', 'error')
      detailKey = ''
    } finally {
      detailLoading = false
    }
  }

  async function doImport() {
    importError = ''
    if (!importText.trim()) {
      importError = 'Tempelkan dokumen JSON profil.'
      return
    }
    let doc: unknown
    try {
      doc = JSON.parse(importText)
    } catch (e) {
      importError = 'JSON tidak valid: ' + (e instanceof Error ? e.message : String(e))
      return
    }
    importing = true
    try {
      const r = await api.importProfile(doc)
      notify(`Profil ${r.key} berhasil diimpor.`, 'success')
      importOpen = false
      importText = ''
      await load()
    } catch (e) {
      importError = e instanceof ApiError ? e.message : 'Gagal mengimpor profil.'
    } finally {
      importing = false
    }
  }

  async function doDelete() {
    if (!deleteTarget) return
    deleting = true
    try {
      await api.deleteProfile(deleteTarget.key)
      notify(`Profil ${deleteTarget.key} dihapus.`, 'success')
      deleteTarget = null
      await load()
    } catch (e) {
      notify(e instanceof ApiError ? e.message : 'Gagal menghapus profil.', 'error')
    } finally {
      deleting = false
    }
  }

  async function copyDetail() {
    try {
      await navigator.clipboard.writeText(detailDoc)
      notify('JSON profil disalin.', 'success')
    } catch {
      notify('Clipboard tidak tersedia.', 'warning')
    }
  }
</script>

<div class="page">
  <div class="page-head">
    <div>
      <h1 class="page-title">Profil inverter</h1>
      <p class="page-sub">
        Peta register Modbus yang dipakai firmware. Profil adalah data — tambah inverter
        baru tanpa mengubah server atau firmware.
      </p>
    </div>
    <div class="page-actions">
      <button class="btn btn-sm" type="button" on:click={load}>
        <Icon name="refresh" size={14} /> Segarkan
      </button>
      <button class="btn btn-primary btn-sm" type="button" on:click={() => (importOpen = true)}>
        <Icon name="upload" size={14} /> Impor profil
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
      <input class="input" style="padding-left:34px" placeholder="Cari vendor, model, tag…" bind:value={query} />
    </div>
    <span class="badge">{profiles.length} profil</span>
    <span class="badge badge-ok">{profiles.filter((p) => p.builtin).length} bawaan</span>
  </div>

  {#if loading && profiles.length === 0}
    <div class="grid grid-3">
      {#each [1, 2, 3] as i}
        <div class="skeleton" style="height:200px"></div>
      {/each}
    </div>
  {:else if filtered.length === 0}
    <div class="card empty">
      <div class="empty-icon"><Icon name="chart" size={23} /></div>
      <div style="font-weight:700;margin-bottom:5px">Tidak ada profil</div>
      <p class="muted tiny" style="margin:0 auto 16px;max-width:42ch">
        Impor dokumen JSON sesuai skema InverterHub untuk menambah dukungan inverter.
      </p>
      <button class="btn btn-primary btn-sm" type="button" on:click={() => (importOpen = true)}>
        <Icon name="upload" size={14} /> Impor profil
      </button>
    </div>
  {:else}
    <div class="grid grid-3">
      {#each filtered as p (p.key)}
        <div class="card">
          <div class="card-pad">
            <div class="row" style="align-items:flex-start;gap:11px">
              <div class="device-avatar"><Icon name="chart" size={19} /></div>
              <div style="min-width:0;flex:1">
                <div class="device-name">{p.vendor} {p.model}</div>
                <div class="mono tiny muted" style="margin-top:2px">{p.key}</div>
              </div>
              <span class="badge" class:badge-ok={p.builtin}>{p.builtin ? 'Bawaan' : 'Kustom'}</span>
            </div>

            <p class="tiny muted" style="margin-top:11px;line-height:1.55;min-height:34px">
              {p.description || 'Tidak ada deskripsi.'}
            </p>

            <div class="row wrap" style="gap:6px;margin-top:12px">
              <span class="badge">{p.metricCount} metrik</span>
              <span class="badge">{p.writableCount} setting</span>
              <span class="badge">{p.baudrate} baud</span>
              <span class="badge">in {p.inputSize} / hold {p.holdingSize}</span>
            </div>

            {#if p.tags?.length}
              <div class="row wrap" style="gap:5px;margin-top:8px">
                {#each p.tags as tag}
                  <span class="tiny muted">#{tag}</span>
                {/each}
              </div>
            {/if}

            <div class="row" style="margin-top:14px;gap:8px">
              <button class="btn btn-sm" type="button" on:click={() => openDetail(p)}>
                <Icon name="eye" size={14} /> Lihat JSON
              </button>
              {#if !p.builtin}
                <button class="btn btn-sm btn-danger" type="button" on:click={() => (deleteTarget = p)}>
                  <Icon name="trash" size={14} />
                </button>
              {/if}
            </div>
          </div>
        </div>
      {/each}
    </div>
  {/if}
</div>

{#if detailKey}
  <Modal title={`Profil ${detailKey}`} subtitle={detailBuiltin ? 'Profil bawaan — tidak dapat diubah atau dihapus.' : 'Profil kustom.'} wide onClose={() => (detailKey = '')}>
    {#if detailLoading}
      <div class="skeleton" style="height:300px"></div>
    {:else}
      <div class="row-between" style="margin-bottom:10px">
        <span class="badge" class:badge-ok={detailBuiltin}>{detailBuiltin ? 'Bawaan' : 'Kustom'}</span>
        <button class="btn btn-sm" type="button" on:click={copyDetail}>
          <Icon name="copy" size={14} /> Salin JSON
        </button>
      </div>
      <pre
        class="mono"
        style="margin:0;max-height:52vh;overflow:auto;background:#080e19;border:1px solid var(--line-soft);border-radius:12px;padding:14px;font-size:11.5px;line-height:1.6">{detailDoc}</pre>
    {/if}
  </Modal>
{/if}

{#if importOpen}
  <Modal title="Impor profil inverter" subtitle="Tempel dokumen JSON. Profil bawaan tidak akan tertimpa." wide onClose={() => (importOpen = false)}>
    <div class="stack">
      {#if importError}
        <div class="login-error">{importError}</div>
      {/if}
      <textarea
        class="textarea"
        style="min-height:320px"
        bind:value={importText}
        spellcheck="false"
        placeholder={sample}
      ></textarea>
      <div class="row-between">
        <span class="hint">Skema: key, vendor, model, read.blocks, decoder, canonical, writable.</span>
        <button class="btn btn-sm" type="button" on:click={() => (importText = sample)}>
          Muat contoh
        </button>
      </div>
    </div>
    <div slot="footer">
      <button class="btn" type="button" on:click={() => (importOpen = false)}>Batal</button>
      <button class="btn btn-primary" type="button" on:click={doImport} disabled={importing}>
        {importing ? 'Mengimpor…' : 'Impor profil'}
      </button>
    </div>
  </Modal>
{/if}

{#if deleteTarget}
  <Modal title="Hapus profil?" subtitle={deleteTarget.key} onClose={() => (deleteTarget = null)}>
    <p class="tiny muted" style="line-height:1.6">
      Profil <strong style="color:var(--text)">{deleteTarget.vendor} {deleteTarget.model}</strong>
      akan dihapus permanen. Perangkat yang masih memakai profil ini tidak akan bisa
      menerima konfigurasi sampai dipindahkan ke profil lain.
    </p>
    <div slot="footer">
      <button class="btn" type="button" on:click={() => (deleteTarget = null)}>Batal</button>
      <button class="btn btn-danger" type="button" on:click={doDelete} disabled={deleting}>
        {deleting ? 'Menghapus…' : 'Hapus profil'}
      </button>
    </div>
  </Modal>
{/if}
