<script lang="ts">
  import Icon from './Icon.svelte'
  export let title = ''
  export let subtitle = ''
  export let wide = false
  export let onClose: (() => void) | null = null
</script>

<div
  class="modal-overlay"
  role="presentation"
  on:click|self={() => onClose && onClose()}
>
  <div class="modal" class:wide role="dialog" aria-modal="true" aria-label={title}>
    <div class="modal-head">
      <div>
        <div class="modal-title">{title}</div>
        {#if subtitle}<div class="card-sub">{subtitle}</div>{/if}
      </div>
      {#if onClose}
        <button class="icon-btn" type="button" aria-label="Tutup" on:click={onClose}>
          <Icon name="x" size={16} />
        </button>
      {/if}
    </div>
    <div class="modal-body">
      <slot />
    </div>
    {#if $$slots.footer}
      <div class="modal-foot">
        <slot name="footer" />
      </div>
    {/if}
  </div>
</div>
