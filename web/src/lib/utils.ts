const nf = new Intl.NumberFormat('id-ID', { maximumFractionDigits: 1 })
const nf0 = new Intl.NumberFormat('id-ID', { maximumFractionDigits: 0 })

export function fmtW(w: number | null | undefined, digits = 0): string {
  if (w === null || w === undefined || !isFinite(w)) return '—'
  if (Math.abs(w) >= 1000) {
    return (w / 1000).toLocaleString('id-ID', {
      minimumFractionDigits: 1,
      maximumFractionDigits: 2,
    }) + ' kW'
  }
  return (digits ? nf : nf0).format(w) + ' W'
}

export function fmtKwh(kwh: number | null | undefined): string {
  if (kwh === null || kwh === undefined || !isFinite(kwh)) return '—'
  return kwh.toLocaleString('id-ID', { minimumFractionDigits: 2, maximumFractionDigits: 2 }) + ' kWh'
}

export function fmtPct(v: number | null | undefined): string {
  if (v === null || v === undefined || !isFinite(v)) return '—'
  return Math.round(v) + '%'
}

export function fmtTemp(v: number | null | undefined): string {
  if (v === null || v === undefined || !isFinite(v)) return '—'
  return v.toLocaleString('id-ID', { maximumFractionDigits: 1 }) + '°C'
}

export function fmtVolt(v: number | null | undefined): string {
  if (v === null || v === undefined || !isFinite(v)) return '—'
  return v.toLocaleString('id-ID', { maximumFractionDigits: 1 }) + ' V'
}

export function fmtAmp(v: number | null | undefined): string {
  if (v === null || v === undefined || !isFinite(v)) return '—'
  return v.toLocaleString('id-ID', { maximumFractionDigits: 1 }) + ' A'
}

export function fmtNumber(v: unknown, digits = 2): string {
  const n = typeof v === 'number' ? v : Number(v)
  if (!isFinite(n)) return String(v ?? '—')
  return n.toLocaleString('id-ID', { maximumFractionDigits: digits })
}

export function timeAgo(iso: string | null | undefined): string {
  if (!iso) return 'belum pernah'
  const t = new Date(iso).getTime()
  if (!isFinite(t)) return '—'
  const diff = Math.max(0, Date.now() - t) / 1000
  if (diff < 45) return 'baru saja'
  if (diff < 3600) return Math.round(diff / 60) + ' menit lalu'
  if (diff < 86400) return Math.round(diff / 3600) + ' jam lalu'
  if (diff < 86400 * 30) return Math.round(diff / 86400) + ' hari lalu'
  return new Date(iso).toLocaleDateString('id-ID')
}

export function fmtDateTime(iso: string | null | undefined): string {
  if (!iso) return '—'
  const d = new Date(iso)
  if (!isFinite(d.getTime())) return '—'
  return d.toLocaleString('id-ID', {
    day: '2-digit',
    month: 'short',
    year: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  })
}

export function fmtTime(iso: string | null | undefined): string {
  if (!iso) return '—'
  const d = new Date(iso)
  if (!isFinite(d.getTime())) return '—'
  return d.toLocaleTimeString('id-ID', { hour: '2-digit', minute: '2-digit' })
}

export function fmtDate(iso: string | null | undefined): string {
  if (!iso) return '—'
  const d = new Date(iso)
  if (!isFinite(d.getTime())) return '—'
  return d.toLocaleDateString('id-ID', { day: '2-digit', month: 'short' })
}

export function statusLabel(status?: string): string {
  switch (status) {
    case 'online':
      return 'Online'
    case 'stale':
      return 'Terlambat'
    case 'offline':
      return 'Offline'
    default:
      return status || '—'
  }
}

export function severityLabel(sev: string): string {
  switch (sev) {
    case 'critical':
      return 'Kritis'
    case 'warning':
      return 'Peringatan'
    default:
      return 'Info'
  }
}

export function statusClass(status?: string): string {
  if (status === 'online') return 'badge badge-ok'
  if (status === 'stale') return 'badge badge-warn'
  return 'badge badge-muted'
}

export function titleForRoute(name: string): string {
  switch (name) {
    case 'dashboard':
      return 'Dashboard'
    case 'devices':
      return 'Perangkat'
    case 'device':
      return 'Detail Perangkat'
    case 'profiles':
      return 'Profil Inverter'
    case 'alerts':
      return 'Alarm'
    case 'settings':
      return 'Pengaturan'
    default:
      return 'InverterHub'
  }
}

export function clamp(v: number, lo: number, hi: number): number {
  return Math.max(lo, Math.min(hi, v))
}

export function initials(name: string): string {
  return (name || '?')
    .split(/\s+/)
    .slice(0, 2)
    .map((s) => s[0]?.toUpperCase() || '')
    .join('')
}

export function totalOf(days: { pvKwh: number; loadKwh: number }[]): { pv: number; load: number } {
  return days.reduce(
    (acc, d) => {
      acc.pv += d.pvKwh || 0
      acc.load += d.loadKwh || 0
      return acc
    },
    { pv: 0, load: 0 },
  )
}

export function batteryLabel(w: number | null | undefined): string {
  if (w === null || w === undefined || !isFinite(w)) return '—'
  if (Math.abs(w) < 25) return 'Idle'
  return w > 0 ? 'Discharge' : 'Charge'
}
