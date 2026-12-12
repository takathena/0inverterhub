import { writable } from 'svelte/store'
import type { InverterEvent, User } from './types'

export const me = writable<User | null>(null)
export const authReady = writable(false)
export const unread = writable(0)
export const live = writable(false)
export const lastEvent = writable<InverterEvent | null>(null)

export type ToastKind = 'info' | 'success' | 'warning' | 'error'
export interface Toast {
  id: number
  message: string
  kind: ToastKind
}

export const toasts = writable<Toast[]>([])
let seq = 0

export function notify(message: string, kind: ToastKind = 'info', durationMs = 4200) {
  const id = ++seq
  toasts.update((list) => [...list, { id, message, kind }])
  setTimeout(() => dismissToast(id), durationMs)
}

export function dismissToast(id: number) {
  toasts.update((list) => list.filter((t) => t.id !== id))
}
