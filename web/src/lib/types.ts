export interface User {
  id: string
  name: string
  email: string
  role: 'admin' | 'user' | string
  createdAt?: string
}

export interface Reading {
  ts: string
  pvW: number
  loadW: number
  battW: number
  soc: number
  gridW: number
  gridV: number
  batV: number
  tempC: number
  fault: number
  warning: number
  pvWh?: number
  loadWh?: number
  roomTempC?: number | null
  roomHumidity?: number | null
  data?: Record<string, number>
}

export interface Daily {
  day: string
  pvKwh: number
  loadKwh: number
  battChargeKwh: number
  battDischargeKWh: number
  gridImportKwh: number
  gridExportKwh: number
  pvPeakW?: number
  loadPeakW?: number
  socMin?: number
  socMax?: number
  tempMaxC?: number
  samples?: number
}

export interface Device {
  id: string
  name: string
  serial: string
  profileKey: string
  location: string
  timezone: string
  status: 'online' | 'offline' | 'stale'
  tokenHint: string
  lastSeenAt: string | null
  pollIntervalSec: number
  ratedW: number
  tariffPerKwh: number
  exportTariffPerKwh: number
  wifiSsid: string
  deviceIp: string
  createdAt: string
  vendor: string
  model: string
  protocol: string
  latest?: Reading | null
  today?: Daily | null
}

export interface ProfileSummary {
  key: string
  vendor: string
  model: string
  protocol: string
  baudrate: number
  description: string
  builtin: boolean
  metricCount: number
  writableCount: number
  inputSize: number
  holdingSize: number
  tags?: string[]
}

export interface WritableSpec {
  id: string
  label: string
  reg: number
  type?: string
  options?: string[]
  choices?: { label: string; value: number }[]
  min?: number | null
  max?: number | null
  step?: number | null
  scale?: number | null
  danger?: boolean
  dangerNote?: string
  hint?: string
  flags?: { key: string; label: string; bit: number }[]
  value?: unknown
  desired?: unknown
}

export interface SeriesPoint {
  ts: string
  pvW: number
  loadW: number
  battW: number
  soc: number
  gridW: number
  tempC: number
  roomTempC?: number | null
}

export interface Alert {
  id: string
  deviceId: string
  deviceName?: string
  type: string
  severity: 'info' | 'warning' | 'critical'
  message: string
  ts: string
  readAt: string | null
}

export interface Command {
  id: string
  reg: number
  value: number
  label: string
  key: string
  status: string
  detail: string
  createdAt: string
  sentAt: string | null
  resultAt: string | null
}

export interface SettingsData {
  values: Record<string, unknown>
  desired: Record<string, unknown>
  syncedAt: string | null
  writable: WritableSpec[]
  pending: Command[]
  recent: Command[]
}

export interface DashboardData {
  device: Device
  profile: any
  latest: Reading | null
  today: Daily | null
  series24: SeriesPoint[]
  series7d: SeriesPoint[]
  daily: Daily[]
  alerts: Alert[]
  settings: {
    values: Record<string, unknown>
    desired: Record<string, unknown>
    syncedAt: string | null
    pending: number
    available: WritableSpec[]
  }
  stats: { pvMin24: number; pvMax24: number; pvAvg24: number; points24: number; points7d: number }
  serverTime: string
}

export interface OverviewData {
  devices: Device[]
  totals: Record<string, number>
  devicesTotal: number
  devicesOnline: number
  alerts: Alert[]
  serverTime: string
}

export interface InverterEvent {
  type: 'reading' | 'alert' | 'hello'
  deviceId?: string
  reading?: Reading
  alert?: Alert
}

export interface CompareDay {
  day: string
  pvKwh: number
  loadKwh: number
  battChargeKwh: number
  battDischargeKwh: number
  gridImportKwh: number
  gridExportKwh: number
  pvPeakW: number
  loadPeakW: number
  socMin: number
  socMax: number
  tempMaxC: number
  samples: number
  importCost: number
  exportValue: number
  netCost: number
  savings: number
}

export interface CompareTotals {
  pvKwh: number
  loadKwh: number
  battChargeKwh: number
  battDischargeKwh: number
  gridImportKwh: number
  gridExportKwh: number
  pvPeakW: number
  loadPeakW: number
  socAvg: number
  socMin: number
  socMax: number
  tempMaxC: number
  samples: number
  days: number
  coveragePct: number
  pvPerKw: number
  importCost: number
  exportValue: number
  netCost: number
  baselineCost: number
  savings: number
}

export interface CompareSide {
  deviceId: string
  deviceName: string
  from: string
  to: string
  ratedW: number
  tariffPerKwh: number
  exportTariffPerKwh: number
  hasTariff: boolean
  totals: CompareTotals
  daily: CompareDay[]
}

export interface CompareResult {
  a: CompareSide
  b: CompareSide
}
