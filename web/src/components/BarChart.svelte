<script lang="ts">
  import { fmtNumber } from '../lib/utils'

  interface BarSeries {
    key: string
    label: string
    color: string
  }

  export let data: Array<Record<string, any>> = []
  export let bars: BarSeries[] = []
  export let labelKey = 'label'
  export let height = 170
  export let unit = 'kWh'
  export let decimals = 2

  let hover = -1

  $: rows = data || []
  $: maxVal = Math.max(
    1,
    ...rows.flatMap((r) => bars.map((b) => Math.max(0, Number(r[b.key]) || 0))),
  )
  $: hovered = hover >= 0 && hover < rows.length ? rows[hover] : null
</script>

<div class="chart-wrap">
  {#if bars.length}
    <div class="legend" style="margin-bottom:10px">
      {#each bars as b}
        <span class="legend-item">
          <span class="legend-dot" style="background:{b.color}"></span>{b.label}
        </span>
      {/each}
    </div>
  {/if}

  {#if !rows.length}
    <div class="empty" style="padding:34px 10px">Belum ada data energi harian.</div>
  {:else}
    <div class="bars" style={`height:${height}px`}>
      {#each rows as r, i}
        <div
          class="bar-group"
          role="presentation"
          on:mouseenter={() => (hover = i)}
          on:mouseleave={() => (hover = -1)}
        >
          {#each bars as b}
            {@const v = Math.max(0, Number(r[b.key]) || 0)}
            <div
              class="bar"
              style={`height:${(v / maxVal) * 100}%; background:${b.color}; opacity:${
                hover === -1 || hover === i ? 1 : 0.45
              }`}
              title={`${r[labelKey]}: ${fmtNumber(v, decimals)} ${unit}`}
            ></div>
          {/each}
        </div>
      {/each}
    </div>
    <div class="row-between" style="margin-top:8px">
      <span class="tiny muted">{rows.length ? rows[0][labelKey] : ''}</span>
      {#if hovered}
        <span class="tiny" style="color:var(--text)">
          {hovered[labelKey]} ·
          {#each bars as b, i}
            {i > 0 ? ' · ' : ''}{b.label}: {fmtNumber(hovered[b.key], decimals)}
          {/each}
          {unit}
        </span>
      {:else}
        <span class="tiny muted">arahkan kursor untuk detail</span>
      {/if}
      <span class="tiny muted">{rows.length ? rows[rows.length - 1][labelKey] : ''}</span>
    </div>
  {/if}
</div>
