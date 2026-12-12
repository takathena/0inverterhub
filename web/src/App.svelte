<script lang="ts">
  import { onMount } from 'svelte'
  import Sidebar from './components/Sidebar.svelte'
  import ToastHost from './components/ToastHost.svelte'
  import Topbar from './components/Topbar.svelte'
  import Icon from './components/Icon.svelte'
  import { api, subscribeEvents } from './lib/api'
  import { navigate, route } from './lib/router'
  import { authReady, lastEvent, live, me, unread } from './lib/stores'
  import Alerts from './pages/Alerts.svelte'
  import Compare from './pages/Compare.svelte'
  import Dashboard from './pages/Dashboard.svelte'
  import DeviceDetail from './pages/DeviceDetail.svelte'
  import Devices from './pages/Devices.svelte'
  import Login from './pages/Login.svelte'
  import Profiles from './pages/Profiles.svelte'
  import Settings from './pages/Settings.svelte'

  let menuOpen = false
  let stopEvents: (() => void) | null = null

  onMount(() => {
    api
      .me()
      .then((r) => {
        me.set(r.user)
        unread.set(r.unreadAlerts)
      })
      .catch(() => me.set(null))
      .finally(() => authReady.set(true))
  })

  $: if ($authReady) {
    if ($me) {
      startStream()
    } else {
      stopStream()
    }
  }

  $: if ($me && $route.name === 'login') {
    navigate('/')
  }

  function startStream() {
    if (stopEvents) return
    stopEvents = subscribeEvents(
      (e) => {
        lastEvent.set(e)
        if (e.type === 'alert') unread.update((n) => n + 1)
      },
      {
        onOpen: () => live.set(true),
        onError: () => live.set(false),
      },
    )
    live.set(true)
  }

  function stopStream() {
    if (stopEvents) {
      stopEvents()
      stopEvents = null
    }
    live.set(false)
  }
</script>

<svelte:head>
  <title>InverterHub — Monitoring Inverter</title>
</svelte:head>

{#if !$authReady}
  <div class="boot">
    <div class="brand-mark" style="width:46px;height:46px">
      <Icon name="zap" size={24} />
    </div>
    <div class="brand-name" style="font-size:18px">InverterHub</div>
    <div class="tiny muted">Menyiapkan dashboard…</div>
  </div>
{:else if !$me}
  <Login />
{:else}
  <div class="app-shell">
    {#if menuOpen}
      <div
        class="sidebar-scrim"
        role="presentation"
        on:click={() => (menuOpen = false)}
      ></div>
    {/if}

    <Sidebar open={menuOpen} onNavigate={() => (menuOpen = false)} />

    <div class="main">
      <Topbar onMenu={() => (menuOpen = true)} />

      {#if $route.name === 'dashboard'}
        <Dashboard />
      {:else if $route.name === 'devices'}
        <Devices />
      {:else if $route.name === 'device' && $route.id}
        <DeviceDetail />
      {:else if $route.name === 'profiles'}
        <Profiles />
      {:else if $route.name === 'alerts'}
        <Alerts />
      {:else if $route.name === 'compare'}
        <Compare />
      {:else if $route.name === 'settings'}
        <Settings />
      {:else}
        <Dashboard />
      {/if}
    </div>
  </div>
{/if}

<ToastHost />
