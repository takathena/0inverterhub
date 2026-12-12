<script lang="ts">
  import { dismissToast, toasts } from '../lib/stores'
  import Icon from './Icon.svelte'
  const icons: Record<string, string> = {
    success: 'check',
    error: 'alert',
    warning: 'alert',
    info: 'info',
  }
</script>

<div class="toast-host" aria-live="polite">
  {#each $toasts as t (t.id)}
    <div class="toast {t.kind}" role="status">
      <span style="color: var(--{t.kind === 'error' ? 'danger' : t.kind === 'warning' ? 'warn' : t.kind === 'success' ? 'ok' : 'accent-2'})">
        <Icon name={icons[t.kind] || 'info'} size={16} />
      </span>
      <div style="flex:1">{t.message}</div>
      <button class="icon-btn" style="width:24px;height:24px;border:0;background:transparent" aria-label="Tutup" on:click={() => dismissToast(t.id)}>
        <Icon name="x" size={13} />
      </button>
    </div>
  {/each}
</div>
