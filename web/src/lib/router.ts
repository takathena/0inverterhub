import { writable } from 'svelte/store'

export interface Route {
  name: 'dashboard' | 'devices' | 'device' | 'profiles' | 'alerts' | 'compare' | 'settings' | 'login'
  path: string
  id?: string
}

export function parseRoute(hash = window.location.hash): Route {
  const raw = (hash || '#/').replace(/^#/, '') || '/'
  const path = raw.split('?')[0]
  const parts = path.split('/').filter(Boolean)
  if (parts.length === 0) return { name: 'dashboard', path: '/' }
  if (parts[0] === 'devices' && parts[1]) return { name: 'device', path, id: decodeURIComponent(parts[1]) }
  if (parts[0] === 'devices') return { name: 'devices', path }
  if (parts[0] === 'profiles') return { name: 'profiles', path }
  if (parts[0] === 'alerts') return { name: 'alerts', path }
  if (parts[0] === 'compare') return { name: 'compare', path }
  if (parts[0] === 'settings') return { name: 'settings', path }
  if (parts[0] === 'login') return { name: 'login', path }
  return { name: 'dashboard', path: '/' }
}

export const route = writable<Route>(typeof window === 'undefined' ? { name: 'dashboard', path: '/' } : parseRoute())

if (typeof window !== 'undefined') {
  window.addEventListener('hashchange', () => route.set(parseRoute()))
}

export function navigate(path: string) {
  const target = path.startsWith('/') ? path : '/' + path
  if (window.location.hash === '#' + target) {
    route.set(parseRoute('#' + target))
  } else {
    window.location.hash = target
  }
}
