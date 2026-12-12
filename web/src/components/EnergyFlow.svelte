<script lang="ts">
  import Icon from './Icon.svelte'
  import { fmtNumber, fmtW, timeAgo } from '../lib/utils'

  export let pvW: number | null | undefined = 0
  export let loadW: number | null | undefined = 0
  export let battW: number | null | undefined = 0
  export let soc: number | null | undefined = null
  export let gridW: number | null | undefined = 0
  export let latestTs: string | null | undefined = null

  const THRESH = 5
  const C_PV = '#ffb347'
  const C_BATT = '#a78bfa'
  const C_LOAD = '#5aa8ff'
  const C_GRID = '#38e0b0'

  // Ikon garis 24x24 (selaras komponen Icon) dirender sebagai markup SVG.
  const ICONS: Record<string, string> = {
    sun: '<circle cx="12" cy="12" r="4"/><path d="M12 2v2m0 16v2M4.9 4.9l1.4 1.4m11.4 11.4 1.4 1.4M2 12h2m16 0h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4"/>',
    battery:
      '<rect x="2" y="7" width="17" height="10" rx="2.5"/><path d="M22 10.5v3"/><path d="M6 10.5v3M10 10.5v3"/>',
    home: '<path d="M3 10.6 12 3l9 7.6V20a1 1 0 0 1-1 1h-5.2v-6.4H9.2V21H4a1 1 0 0 1-1-.8Z"/>',
    plug: '<path d="M9 2v6M15 2v6"/><path d="M6 8h12v3a6 6 0 0 1-12 0Z"/><path d="M12 17v5"/>',
    zap: '<path d="M13 2 4.5 13.5H11l-1 8.5 8.5-11.5H12l1-8.5Z"/>',
  }

  const pv = pvW || 0
  const load = loadW || 0
  const batt = battW || 0
  const grid = gridW || 0

  $: pvActive = pv > THRESH
  $: loadActive = load > THRESH
  $: battCharging = batt < -THRESH
  $: battDischarging = batt > THRESH
  $: battActive = battCharging || battDischarging
  $: gridImporting = grid > THRESH
  $: gridExporting = grid < -THRESH
  $: gridActive = gridImporting || gridExporting

  $: battLabel = battCharging
    ? `↑ ${fmtW(Math.abs(batt))}`
    : battDischarging
      ? `↓ ${fmtW(batt)}`
      : fmtW(0)
  $: gridLabel = gridExporting ? `Ekspor ${fmtW(Math.abs(grid))}` : fmtW(grid)

  $: ageMs = latestTs ? Date.now() - new Date(latestTs).getTime() : null
  $: liveState =
    !latestTs || ageMs === null
      ? 'none'
      : ageMs < 60_000
        ? 'live'
        : ageMs < 10 * 60_000
          ? 'recent'
          : 'stale'
  $: statusText =
    liveState === 'live'
      ? 'langsung'
      : liveState === 'recent'
        ? `terakhir ${timeAgo(latestTs)}`
        : liveState === 'stale'
          ? `data terakhir ${timeAgo(latestTs)}`
          : 'menunggu data'

  function nodeOpacity(active: boolean): number {
    return active ? 1 : 0.55
  }
  function pathStyle(active: boolean, color: string): string {
    return active
      ? `stroke:${color}; filter:drop-shadow(0 0 3px ${color})`
      : 'stroke:var(--muted-2)'
  }
</script>

<div class="card card-pad flow-card">
  <div class="row-between" style="margin-bottom:4px">
    <div class="row" style="gap:8px;min-width:0">
      <span style="color:var(--warn);display:inline-flex"><Icon name="zap" size={17} /></span>
      <div class="card-title">Aliran energi langsung</div>
    </div>
    <span class="row" style="gap:7px">
      <span
        class="live-dot"
        style={`background:${liveState === 'live' ? 'var(--ok)' : liveState === 'none' ? 'var(--muted-2)' : 'var(--warn)'};box-shadow:none`}
      ></span>
      <span class="tiny" style="color:var(--muted)">{statusText}</span>
    </span>
  </div>

  <div class="flow-stage">
    <svg viewBox="0 0 720 340" class="flow-svg" role="img" aria-label="Diagram aliran energi">
      <!-- Garis aliran: rute tegak siku (kotak/Z), sudut 90° tegas -->
      <path
        d="M 104 82 H 218 V 150 H 331"
        class="flow-path"
        class:flow-active={pvActive}
        stroke-width="2.2"
        style={pathStyle(pvActive, C_PV)}
      />
      <path
        d="M 395 150 H 502 V 87 H 574"
        class="flow-path"
        class:flow-active={battActive}
        class:flow-reverse={battDischarging}
        stroke-width="2.2"
        style={pathStyle(battActive, C_BATT)}
      />
      <path
        d="M 395 190 H 502 V 262 H 569"
        class="flow-path"
        class:flow-active={loadActive}
        stroke-width="2.2"
        style={pathStyle(loadActive, C_LOAD)}
      />
      <path
        d="M 104 259 H 218 V 190 H 331"
        class="flow-path"
        class:flow-active={gridActive}
        class:flow-reverse={gridExporting}
        stroke-width="2.2"
        style={pathStyle(gridActive, C_GRID)}
      />

      <!-- PLTS -->
      <g opacity={nodeOpacity(pvActive)}>
        <g transform="translate(75.2 53.2) scale(2.4)" fill="none" stroke={C_PV} stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round">
          {@html ICONS.sun}
        </g>
        <text x="104" y="136" text-anchor="middle" font-size="11" font-weight="700" fill="var(--text)">PLTS</text>
        <text x="104" y="152" text-anchor="middle" font-size="13" font-weight="700" fill={C_PV}>{fmtW(pv)}</text>
      </g>

      <!-- Baterai -->
      <g opacity={nodeOpacity(battActive)}>
        <g transform="translate(573.6 55.6) scale(2.2)" fill="none" stroke={C_BATT} stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round">
          {@html ICONS.battery}
        </g>
        <text x="600" y="136" text-anchor="middle" font-size="11" font-weight="700" fill="var(--text)">
          BATERAI · {soc === null || soc === undefined ? '—' : `${fmtNumber(soc, 0)}%`}
        </text>
        <text x="600" y="152" text-anchor="middle" font-size="12" font-weight="700" fill={C_BATT}>{battLabel}</text>
      </g>

      <!-- Beban -->
      <g opacity={nodeOpacity(loadActive)}>
        <g transform="translate(568.8 230.8) scale(2.6)" fill="none" stroke={C_LOAD} stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round">
          {@html ICONS.home}
        </g>
        <text x="600" y="316" text-anchor="middle" font-size="11" font-weight="700" fill="var(--text)">BEBAN</text>
        <text x="600" y="332" text-anchor="middle" font-size="13" font-weight="700" fill={C_LOAD}>{fmtW(load)}</text>
      </g>

      <!-- PLN / grid -->
      <g opacity={nodeOpacity(gridActive)}>
        <g transform="translate(75.2 230.2) scale(2.4)" fill="none" stroke={C_GRID} stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round">
          {@html ICONS.plug}
        </g>
        <text x="104" y="310" text-anchor="middle" font-size="11" font-weight="700" fill="var(--text)">PLN</text>
        <text x="104" y="326" text-anchor="middle" font-size="12" font-weight="700" fill={C_GRID}>{gridLabel}</text>
      </g>

      <!-- Inverter (tengah) -->
      <g>
        <text
          x="363"
          y="120"
          text-anchor="middle"
          font-size="10.5"
          font-weight="700"
          letter-spacing="1.6"
          fill="var(--muted)"
        >
          INVERTER
        </text>
        <rect x="331" y="128" width="64" height="84" rx="10" fill="var(--panel-2)" stroke="var(--line)" stroke-width="1.5" />
        <g transform="translate(343.8 150.8) scale(1.6)" fill="none" stroke={C_PV} stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
          {@html ICONS.zap}
        </g>
      </g>

    </svg>
  </div>
</div>

<style>
  .flow-card {
    overflow: hidden;
  }
  .flow-stage {
    width: 100%;
    max-width: 900px;
    margin: 0 auto;
  }
  .flow-svg {
    width: 100%;
    height: auto;
    display: block;
  }
  .flow-path {
    fill: none;
    stroke-dasharray: 6 10;
    opacity: 0.35;
  }
  .flow-active {
    opacity: 1;
    animation: flow-dash 1s linear infinite;
  }
  .flow-reverse {
    animation-direction: reverse;
  }
  @keyframes flow-dash {
    to {
      stroke-dashoffset: -16;
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .flow-active {
      animation: none;
    }
  }
</style>
