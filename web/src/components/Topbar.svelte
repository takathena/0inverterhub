<script lang="ts">
  import { route } from '../lib/router'
  import { live, unread } from '../lib/stores'
  import { titleForRoute } from '../lib/utils'
  import Icon from './Icon.svelte'

  export let onMenu: () => void = () => {}
</script>

<header class="topbar">
  <button class="icon-btn mobile-only" type="button" aria-label="Buka menu" on:click={onMenu}>
    <Icon name="menu" size={17} />
  </button>

  <div class="topbar-title">{titleForRoute($route.name)}</div>

  <div class="topbar-spacer"></div>

  <span class="live-pill" title="Status aliran data realtime">
    <span class="live-dot" class:off={!$live}></span>
    {$live ? 'Realtime' : 'Terputus'}
  </span>

  <a href="#/alerts" class="icon-btn" aria-label="Alarm" style="position:relative">
    <Icon name="alert" size={16} />
    {#if $unread > 0}
      <span
        style="position:absolute;top:-3px;right:-3px;min-width:15px;height:15px;border-radius:99px;background:var(--danger);color:#1a0407;font-size:9px;font-weight:800;display:grid;place-items:center;padding:0 3px"
      >{$unread > 9 ? '9+' : $unread}</span>
    {/if}
  </a>
</header>
