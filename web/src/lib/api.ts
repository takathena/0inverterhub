import type {
  Alert,
  Command,
  Daily,
  DashboardData,
  Device,
  CompareResult,
  InverterEvent,
  OverviewData,
  ProfileSummary,
  SettingsData,
  User,
} from './types'

export class ApiError extends Error {
  status: number
  code: string
  constructor(status: number, code: string, message?: string) {
    super(message || code)
    this.status = status
    this.code = code
  }
}

async function request<T>(path: string, init: RequestInit = {}): Promise<T> {
  const headers = new Headers(init.headers || {})
  if (init.body && !headers.has('Content-Type')) headers.set('Content-Type', 'application/json')
  const res = await fetch('/api' + path, {
    credentials: 'include',
    ...init,
    headers,
  })
  const text = await res.text()
  let body: any = null
  if (text) {
    try {
      body = JSON.parse(text)
    } catch {
      body = { message: text }
    }
  }
  if (!res.ok) {
    throw new ApiError(res.status, body?.error || 'http_error', body?.message || res.statusText)
  }
  return body as T
}

const json = (v: unknown) => JSON.stringify(v)

export const api = {
  health: () =>
    request<{ ok: boolean; version: string; db: string; time: string; uptimeSec: number; events: number }>(
      '/health',
    ),
  me: () => request<{ user: User; unreadAlerts: number; deviceCount: number; version: string }>('/auth/me'),
  login: (email: string, password: string) =>
    request<{ user: User }>('/auth/login', { method: 'POST', body: json({ email, password }) }),
  logout: () => request<{ ok: boolean }>('/auth/logout', { method: 'POST' }),
  changePassword: (oldPassword: string, newPassword: string) =>
    request<{ ok: boolean }>('/auth/password', {
      method: 'POST',
      body: json({ oldPassword, newPassword }),
    }),

  overview: () => request<OverviewData>('/overview'),
  devices: () => request<{ devices: Device[] }>('/devices'),
  device: (id: string) => request<{ device: Device; latest: any; today: Daily | null; profile: any }>(`/devices/${id}`),
  createDevice: (payload: {
    name: string
    profileKey: string
    serial?: string
    location?: string
    timezone?: string
    pollIntervalSec?: number
    ratedW?: number
    tariffPerKwh?: number
    exportTariffPerKwh?: number
  }) => request<{ ok: boolean; device: Device; token: string }>('/devices', { method: 'POST', body: json(payload) }),
  updateDevice: (id: string, payload: Record<string, unknown>) =>
    request<{ ok: boolean; device: Device }>(`/devices/${id}`, { method: 'PATCH', body: json(payload) }),
  deleteDevice: (id: string) => request<{ ok: boolean }>(`/devices/${id}`, { method: 'DELETE' }),
  revealToken: (id: string) => request<{ token: string }>(`/devices/${id}/token`),
  regenerateToken: (id: string) =>
    request<{ ok: boolean; token: string }>(`/devices/${id}/token`, { method: 'POST' }),
  dashboard: (id: string) => request<DashboardData>(`/devices/${id}/dashboard`),
  readings: (id: string, hours = 24, bucket = '5m') =>
    request<{ series: any[]; bucket: string }>(`/devices/${id}/readings?hours=${hours}&bucket=${bucket}`),
  series: (id: string, from: string, to: string, res = 'auto') =>
    request<{ series: any[]; resolution: string; bucketSec: number; from: string; to: string }>(
      `/devices/${id}/series?from=${encodeURIComponent(from)}&to=${encodeURIComponent(to)}&res=${res}`,
    ),
  compare: (params: {
    aDevice: string
    aFrom: string
    aTo: string
    bDevice?: string
    bFrom?: string
    bTo?: string
  }) => {
    const q = new URLSearchParams()
    q.set('aDevice', params.aDevice)
    q.set('aFrom', params.aFrom)
    q.set('aTo', params.aTo)
    if (params.bDevice) q.set('bDevice', params.bDevice)
    if (params.bFrom) q.set('bFrom', params.bFrom)
    if (params.bTo) q.set('bTo', params.bTo)
    return request<CompareResult>(`/compare?${q.toString()}`)
  },
  energy: (id: string, days = 30) => request<{ daily: Daily[] }>(`/devices/${id}/energy?days=${days}`),
  settings: (id: string) => request<SettingsData>(`/devices/${id}/settings`),
  setSetting: (id: string, key: string, value: unknown, confirmDanger = false) =>
    request<{ ok: boolean; commandId: string; raw: number }>(`/devices/${id}/settings`, {
      method: 'POST',
      body: json({ key, value, confirmDanger }),
    }),
  commands: (id: string) => request<{ commands: Command[] }>(`/devices/${id}/commands`),

  storage: () =>
    request<{
      retentionDays: number
      hourlyRetentionDays: number
      readings: number
      readingsBytes: number
      hourlyRows: number
      hourlyBytes: number
      dailyRows: number
      dedupeRows: number
      dbBytes: number
      oldestReading: string | null
      newestReading: string | null
    }>('/storage'),

  profiles: () => request<{ profiles: ProfileSummary[] }>('/profiles'),
  profile: (key: string) => request<{ profile: any; builtin: boolean }>(`/profiles/${encodeURIComponent(key)}`),
  importProfile: (doc: unknown) =>
    request<{ ok: boolean; key: string }>('/profiles', { method: 'POST', body: json(doc) }),
  deleteProfile: (key: string) =>
    request<{ ok: boolean }>(`/profiles/${encodeURIComponent(key)}`, { method: 'DELETE' }),

  alerts: (limit = 50, unread = false, deviceId = '') =>
    request<{ alerts: Alert[] }>(
      `/alerts?limit=${limit}${unread ? '&unread=1' : ''}${deviceId ? `&deviceId=${encodeURIComponent(deviceId)}` : ''}`,
    ),
  readAlert: (id: string) => request<{ ok: boolean }>(`/alerts/${id}/read`, { method: 'POST' }),
  readAllAlerts: () => request<{ ok: boolean; updated: number }>('/alerts/read-all', { method: 'POST' }),
}

export function subscribeEvents(
  handler: (e: InverterEvent) => void,
  opts: { onOpen?: () => void; onError?: () => void } = {},
): () => void {
  if (typeof EventSource === 'undefined') return () => {}
  const es = new EventSource('/api/events')
  es.onopen = () => opts.onOpen?.()
  es.onmessage = (ev) => {
    try {
      handler(JSON.parse(ev.data))
    } catch {
      /* ignore */
    }
  }
  es.onerror = () => {
    opts.onError?.()
    /* browser auto-reconnect */
  }
  return () => es.close()
}
