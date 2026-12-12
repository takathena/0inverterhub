<script lang="ts">
  import { api } from '../lib/api'
  import { navigate, route } from '../lib/router'
  import { me, notify, unread } from '../lib/stores'
  import { initials } from '../lib/utils'
  import Icon from './Icon.svelte'

  export let open = false
  export let onNavigate: () => void = () => {}

  const items = [
    { path: '/', label: 'Dashboard', icon: 'home', match: 'dashboard' },
    { path: '/devices', label: 'Perangkat', icon: 'cpu', match: 'devices' },
    { path: '/compare', label: 'Perbandingan', icon: 'activity', match: 'compare' },
    { path: '/alerts', label: 'Alarm', icon: 'alert', match: 'alerts' },
    { path: '/profiles', label: 'Profil Inverter', icon: 'chart', match: 'profiles' },
  ]

  function go(path: string) {
    navigate(path)
    onNavigate()
  }

  async function logout() {
    try {
      await api.logout()
    } catch {
      /* tetap keluar secara lokal */
    }
    me.set(null)
    notify('Anda telah keluar.', 'info')
    navigate('/login')
    onNavigate()
  }

  function isActive(match: string): boolean {
    const name = $route.name
    if (match === 'devices') return name === 'devices' || name === 'device'
    return name === match
  }
</script>

<aside class="sidebar" class:open>
  <div class="brand">
    <div class="brand-mark"><Icon name="zap" size={21} /></div>
    <div>
      <div class="brand-name">InverterHub</div>
      <div class="brand-sub">Solar Monitor</div>
    </div>
  </div>

  <nav class="nav">
    <div class="nav-label">Monitoring</div>
    {#each items as it}
      <button
        type="button"
        class="nav-item"
        class:active={isActive(it.match)}
        on:click={() => go(it.path)}
      >
        <Icon name={it.icon} size={17} />
        <span>{it.label}</span>
        {#if it.match === 'alerts' && $unread > 0}
          <span class="count">{$unread > 99 ? '99+' : $unread}</span>
        {/if}
      </button>
    {/each}

    <div class="nav-label">Sistem</div>
    <button
      type="button"
      class="nav-item"
      class:active={$route.name === 'settings'}
      on:click={() => go('/settings')}
    >
      <Icon name="settings" size={17} />
      <span>Pengaturan</span>
    </button>
  </nav>

  <div class="sidebar-foot">
    <div class="who">
      <div class="avatar">{initials($me?.name || '?')}</div>
      <div style="min-width:0;flex:1">
        <div class="who-name">{$me?.name || 'Pengguna'}</div>
        <div class="who-role">{$me?.role || 'user'}</div>
      </div>
      <button class="icon-btn" type="button" title="Keluar" aria-label="Keluar" on:click={logout}>
        <Icon name="logout" size={15} />
      </button>
    </div>
  </div>
</aside>
