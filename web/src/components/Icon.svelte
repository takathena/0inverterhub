<script lang="ts">
  export let name = 'sun'
  export let size = 18
  export let stroke = 1.9

  const paths: Record<string, string> = {
    sun: `<circle cx="12" cy="12" r="4"/><path d="M12 2v2m0 16v2M4.9 4.9l1.4 1.4m11.4 11.4 1.4 1.4M2 12h2m16 0h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4"/>`,
    moon: `<path d="M21 12.8A8.5 8.5 0 1 1 11.2 3a6.5 6.5 0 0 0 9.8 9.8z"/>`,
    battery: `<rect x="2" y="7" width="17" height="10" rx="2.5"/><path d="M22 10.5v3"/><path d="M6 10.5v3M10 10.5v3"/>`,
    zap: `<path d="M13 2 4.5 13.5H11l-1 8.5 8.5-11.5H12l1-8.5Z"/>`,
    home: `<path d="M3 10.6 12 3l9 7.6V20a1 1 0 0 1-1 1h-5.2v-6.4H9.2V21H4a1 1 0 0 1-1-1Z"/>`,
    cpu: `<rect x="5" y="5" width="14" height="14" rx="2.5"/><rect x="9" y="9" width="6" height="6" rx="1"/><path d="M9 2v3m6-3v3M9 19v3m6-3v3M2 9h3m-3 6h3m14-6h3m-3 6h3"/>`,
    chart: `<path d="M3 3v18h18"/><path d="m7 14 4-4 3.5 3.5L20 7"/>`,
    alert: `<path d="M10.3 3.6 2.5 17.2A2 2 0 0 0 4.2 20h15.6a2 2 0 0 0 1.7-2.8L13.7 3.6a2 2 0 0 0-3.4 0Z"/><path d="M12 9v4m0 3.2v.1"/>`,
    settings: `<path d="M4 6h9m4 0h3M4 12h3m4 0h9M4 18h11m4 0h1"/><circle cx="15" cy="6" r="2.2"/><circle cx="9" cy="12" r="2.2"/><circle cx="17" cy="18" r="2.2"/>`,
    logout: `<path d="M15 3h4a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2h-4"/><path d="m10 17 5-5-5-5"/><path d="M15 12H3"/>`,
    plus: `<path d="M12 5v14M5 12h14"/>`,
    refresh: `<path d="M20 11a8 8 0 1 0-2.3 5.7"/><path d="M20 5v6h-6"/>`,
    key: `<circle cx="7.5" cy="15.5" r="3.5"/><path d="m10.3 12.7 8.2-8.2M16 4l4 4m-6 0 2 2"/>`,
    trash: `<path d="M4 7h16M9 7V4.8A.8.8 0 0 1 9.8 4h4.4a.8.8 0 0 1 .8.8V7m3 0-1 13.2a1 1 0 0 1-1 .8H8a1 1 0 0 1-1-.8L6 7"/>`,
    edit: `<path d="M12 20h9"/><path d="M16.5 3.5a2.1 2.1 0 0 1 3 3L8 18l-4 1 1-4Z"/>`,
    x: `<path d="m6 6 12 12M18 6 6 18"/>`,
    menu: `<path d="M4 6h16M4 12h16M4 18h16"/>`,
    temp: `<path d="M14 14.8V5a2 2 0 0 0-4 0v9.8a4 4 0 1 0 4 0Z"/><path d="M12 8v8"/>`,
    activity: `<path d="M3 12h4l2.5-7 4 14 2.5-7h5"/>`,
    download: `<path d="M12 3v12m0 0 4.5-4.5M12 15l-4.5-4.5"/><path d="M4 17v2a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-2"/>`,
    upload: `<path d="M12 16V4m0 0L7.5 8.5M12 4l4.5 4.5"/><path d="M4 17v2a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-2"/>`,
    check: `<path d="m4.5 12.5 5 5L20 6.5"/>`,
    eye: `<path d="M2 12s3.6-6.5 10-6.5S22 12 22 12s-3.6 6.5-10 6.5S2 12 2 12Z"/><circle cx="12" cy="12" r="2.7"/>`,
    search: `<circle cx="11" cy="11" r="7"/><path d="m20 20-3.5-3.5"/>`,
    shield: `<path d="M12 3 5 6v5.5c0 4.3 3 8 7 9.5 4-1.5 7-5.2 7-9.5V6Z"/><path d="m9 12 2 2 4-4"/>`,
    wifi: `<path d="M3 8.5a14 14 0 0 1 18 0M6 12a9.5 9.5 0 0 1 12 0M9.2 15.4a5 5 0 0 1 5.6 0"/><path d="M12 19h.01"/>`,
    clock: `<circle cx="12" cy="12" r="9"/><path d="M12 7v5l3.2 2"/>`,
    copy: `<rect x="9" y="9" width="11" height="11" rx="2"/><path d="M15 5.5A1.5 1.5 0 0 0 13.5 4H6a2 2 0 0 0-2 2v7.5A1.5 1.5 0 0 0 5.5 15"/>`,
    'arrow-left': `<path d="M19 12H5m0 0 6-6m-6 6 6 6"/>`,
    chevron: `<path d="m9 6 6 6-6 6"/>`,
    plug: `<path d="M9 2v6M15 2v6"/><path d="M6 8h12v3a6 6 0 0 1-12 0Z"/><path d="M12 17v5"/>`,
    filter: `<path d="M3 5h18l-7 8v6l-4 2v-8Z"/>`,
    info: `<circle cx="12" cy="12" r="9"/><path d="M12 11v5m0-8h.01"/>`,
    save: `<path d="M5 3h11l3 3v15H5Z"/><path d="M8 3v6h8V3M8 21v-7h8v7"/>`,
    power: `<path d="M12 3v9"/><path d="M6.3 6.3a8 8 0 1 0 11.4 0"/>`,
  }
</script>

<svg
  width={size}
  height={size}
  viewBox="0 0 24 24"
  fill="none"
  stroke="currentColor"
  stroke-width={stroke}
  stroke-linecap="round"
  stroke-linejoin="round"
  aria-hidden="true"
>{@html paths[name] || paths.sun}</svg>
