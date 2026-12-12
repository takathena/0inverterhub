<script lang="ts">
  import { fmtDate, fmtNumber, fmtTime } from '../lib/utils'

  interface ChartLine {
    key: string
    label: string
    color: string
    dash?: boolean
  }

  export let series: Array<Record<string, any>> = []
  export let lines: ChartLine[] = []
  export let height = 240
  export let unit = ''
  export let zeroBase = true
  export let xMode: 'time' | 'date' = 'time'
  export let decimals = 1

  let hover = -1

  const W = 1000
  const P = { l: 54, r: 14, t: 16, b: 26 }

  $: data = (series || []).filter((p) => p && p.ts)
  $: n = data.length
  $: plotW = W - P.l - P.r
  $: plotH = height - P.t - P.b

  $: values = data.flatMap((d) =>
    lines
      .map((l) => Number(d[l.key]))
      .filter((v) => Number.isFinite(v)),
  )
  $: rawMax = values.length ? Math.max(...values) : 1
  $: rawMin = values.length ? Math.min(...values) : 0
  $: span = rawMax - rawMin || Math.abs(rawMax) || 1
  $: yMax = rawMax + span * 0.08
  $: yMin = zeroBase && rawMin >= 0 ? 0 : rawMin - span * 0.08

  $: yTicks = [0, 1, 2, 3, 4].map((i) => yMin + ((yMax - yMin) * i) / 4)
  $: xTicks = n
    ? [0, Math.floor((n - 1) / 3), Math.floor((2 * (n - 1)) / 3), n - 1].filter(
        (v, i, a) => a.indexOf(v) === i,
      )
    : []

  function xAt(i: number): number {
    if (n <= 1) return P.l + plotW / 2
    return P.l + (plotW * i) / (n - 1)
  }

  function yAt(v: number): number {
    const range = yMax - yMin || 1
    return P.t + plotH * (1 - (v - yMin) / range)
  }

  function pathFor(key: string): string {
    let d = ''
    let started = false
    data.forEach((p, i) => {
      const v = Number(p[key])
      if (!Number.isFinite(v)) return
      d += (started ? ' L' : 'M') + xAt(i).toFixed(2) + ' ' + yAt(v).toFixed(2)
      started = true
    })
    return d
  }

  $: paths = lines.map((l) => ({ ...l, d: pathFor(l.key) }))

  function axisFormat(v: number): string {
    if (!Number.isFinite(v)) return ''
    if (Math.abs(v) >= 10000) return (v / 1000).toFixed(0) + 'k'
    if (Math.abs(v) >= 1000) return (v / 1000).toFixed(1) + 'k'
    return fmtNumber(v, Math.abs(v) < 10 ? 1 : 0)
  }

  function xLabel(ts: string): string {
    return xMode === 'date' ? fmtDate(ts) : fmtTime(ts)
  }

  function onMove(event: MouseEvent) {
    if (!n) return
    const rect = (event.currentTarget as SVGElement).getBoundingClientRect()
    const px = ((event.clientX - rect.left) / rect.width) * W
    const i = Math.round(((px - P.l) / plotW) * (n - 1))
    hover = i >= 0 && i < n ? i : -1
  }

  $: hovered = hover >= 0 && hover < n ? data[hover] : null
</script>

<div class="chart-wrap">
  {#if lines.length}
    <div class="legend" style="margin-bottom:8px">
      {#each lines as l}
        <span class="legend-item">
          <span class="legend-dot" style="background:{l.color}"></span>{l.label}
        </span>
      {/each}
    </div>
  {/if}

  {#if n === 0}
    <div class="empty" style="padding:38px 10px" aria-label="Belum ada data">
      Belum ada data pada rentang ini.
    </div>
  {:else}
    <svg
      class="chart-svg"
      viewBox={`0 0 ${W} ${height}`}
      role="img"
      aria-label="Grafik telemetri"
      on:mousemove={onMove}
      on:mouseleave={() => (hover = -1)}
    >
      <g class="chart-grid">
        {#each yTicks as t}
          <line x1={P.l} x2={W - P.r} y1={yAt(t)} y2={yAt(t)} />
          <text class="chart-axis" x={P.l - 9} y={yAt(t) + 3} text-anchor="end">
            {axisFormat(t)}
          </text>
        {/each}
        {#if yMin < 0 && yMax > 0}
          <line
            x1={P.l}
            x2={W - P.r}
            y1={yAt(0)}
            y2={yAt(0)}
            stroke="#33486c"
            stroke-dasharray="4 4"
          />
        {/if}
        {#each xTicks as i}
          <text
            class="chart-axis"
            x={xAt(i)}
            y={height - 7}
            text-anchor={i === 0 ? 'start' : i === n - 1 ? 'end' : 'middle'}
          >
            {xLabel(data[i].ts)}
          </text>
        {/each}
      </g>

      {#each paths as p}
        <path
          d={p.d}
          fill="none"
          stroke={p.color}
          stroke-width="2.2"
          stroke-linejoin="round"
          stroke-linecap="round"
          stroke-dasharray={p.dash ? '6 5' : undefined}
        />
      {/each}

      {#if hovered}
        <line
          x1={xAt(hover)}
          x2={xAt(hover)}
          y1={P.t}
          y2={P.t + plotH}
          stroke="#5a779e"
          stroke-dasharray="3 4"
        />
        {#each lines as l}
          {#if Number.isFinite(Number(hovered[l.key]))}
            <circle
              cx={xAt(hover)}
              cy={yAt(Number(hovered[l.key]))}
              r="3.6"
              fill="#0b1220"
              stroke={l.color}
              stroke-width="2.4"
            />
          {/if}
        {/each}
      {/if}
    </svg>

    {#if hovered}
      <div
        class="chart-tooltip"
        style={`left:${(xAt(hover) / W) * 100}%; top: 6px`}
      >
        <div class="muted tiny" style="margin-bottom:4px">
          {xMode === 'date' ? fmtDate(hovered.ts) : fmtTime(hovered.ts)}
        </div>
        {#each lines as l}
          <div class="row" style="gap:8px; justify-content:space-between">
            <span class="row" style="gap:5px">
              <span class="legend-dot" style="background:{l.color}"></span>{l.label}
            </span>
            <strong class="mono">
              {fmtNumber(hovered[l.key], decimals)}{unit ? ' ' + unit : ''}
            </strong>
          </div>
        {/each}
      </div>
    {/if}
  {/if}
</div>
