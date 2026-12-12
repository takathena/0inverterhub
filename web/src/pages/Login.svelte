<script lang="ts">
  import Icon from '../components/Icon.svelte'
  import { ApiError, api } from '../lib/api'
  import { navigate } from '../lib/router'
  import { me, notify, unread } from '../lib/stores'

  let email = ''
  let password = ''
  let loading = false
  let error = ''

  async function submit() {
    if (loading) return
    error = ''
    loading = true
    try {
      const r = await api.login(email.trim(), password)
      me.set(r.user)
      unread.set(0)
      notify(`Selamat datang, ${r.user.name}.`, 'success')
      navigate('/')
    } catch (e) {
      error = e instanceof ApiError ? e.message : 'Gagal terhubung ke server.'
    } finally {
      loading = false
    }
  }
</script>

<div class="login-shell">
  <section class="login-art">
    <div class="row" style="gap:10px">
      <div class="brand-mark"><Icon name="zap" size={21} /></div>
      <div>
        <div class="brand-name" style="font-size:18px">InverterHub</div>
        <div class="brand-sub">Multi-inverter solar monitoring</div>
      </div>
    </div>

    <div>
      <h1 class="login-headline">Pantau seluruh <em>inverter</em> dari satu tempat.</h1>
      <p class="login-copy">
        Gateway ESP32 + MAX485 membaca register Modbus inverter, server menyimpan
        telemetri dan energi harian, dan dashboard menampilkannya secara realtime.
      </p>
      <div class="login-chips">
        <span class="chip"><Icon name="sun" size={13} /> Growatt SPF</span>
        <span class="chip"><Icon name="plug" size={13} /> Deye SUN</span>
        <span class="chip"><Icon name="cpu" size={13} /> ESP32 + RS485</span>
        <span class="chip"><Icon name="shield" size={13} /> Profil kustom</span>
      </div>
    </div>

    <div class="tiny muted">
      PostgreSQL · Go · Svelte — arsitektur profil terbuka untuk inverter apa pun
      yang berbicara Modbus RTU.
    </div>
  </section>

  <section class="login-form-wrap">
    <div class="login-card">
      <div class="login-title">Masuk ke dashboard</div>
      <div class="login-sub">Gunakan akun yang dibuat saat instalasi server.</div>

      <form on:submit|preventDefault={submit}>
        <div class="stack">
          <div class="field">
            <label class="label" for="email">Email</label>
            <input
              id="email"
              class="input"
              type="email"
              autocomplete="username"
              placeholder="admin@contoh.id"
              bind:value={email}
              required
            />
          </div>
          <div class="field">
            <label class="label" for="password">Password</label>
            <input
              id="password"
              class="input"
              type="password"
              autocomplete="current-password"
              placeholder="••••••••"
              bind:value={password}
              required
            />
          </div>

          {#if error}
            <div class="login-error">{error}</div>
          {/if}

          <button class="btn btn-primary" type="submit" disabled={loading} style="width:100%;padding:12px">
            {#if loading}
              <span class="spinner"></span> Memeriksa…
            {:else}
              <Icon name="power" size={16} /> Masuk
            {/if}
          </button>
        </div>
      </form>

      <div class="hint" style="margin-top:18px">
        Lupa password? Atur <code>ADMIN_EMAIL</code> dan <code>ADMIN_PASSWORD</code>
        di file <code>.env</code> server lalu restart — password hanya di-set saat
        akun admin pertama kali dibuat.
      </div>
    </div>
  </section>
</div>
