import { Activity, Archive, CalendarDays, ChartNoAxesColumnIncreasing, Flag, Inbox, LayoutDashboard, Lightbulb, PanelsTopLeft } from '@lucide/vue'
import { todayFocusRoute } from '../shared/planner'
import type { LocationQueryValue, RouteLocationNormalizedLoaded, Router } from 'vue-router'

export const workspaceGroups = [
  [
    { name: 'home', label: 'Heute', command: 'Heute öffnen', hint: 'G H', icon: LayoutDashboard },
    { name: 'plan', label: 'Wochenplan', mobileLabel: 'Plan', command: 'Wochenplan öffnen', hint: 'G P', icon: PanelsTopLeft },
    { name: 'log', label: 'Kalender', command: 'Kalender öffnen', hint: 'G K', icon: CalendarDays },
  ],
  [
    { name: 'inbox', label: 'Inbox', command: 'Inbox öffnen', hint: 'G E', icon: Inbox },
    { name: 'activities', label: 'Aktivitäten', command: 'Aktivitäten öffnen', hint: 'G T', icon: Activity },
    { name: 'ideas', label: 'Ideen', command: 'Ideen öffnen', hint: 'G I', icon: Lightbulb },
  ],
  [
    { name: 'goals', label: 'Ziele', command: 'Ziele öffnen', hint: 'G Z', icon: Flag },
    { name: 'review', label: 'Rückblick', command: 'Wochenrückblick öffnen', hint: 'G R', icon: ChartNoAxesColumnIncreasing },
    { name: 'history', label: 'Archiv', command: 'Archiv durchsuchen', hint: 'G A', icon: Archive },
  ],
] as const

export type WorkspaceDestination = (typeof workspaceGroups)[number][number]
const mobileNames = ['home', 'plan', 'inbox', 'ideas']
const destinations = workspaceGroups.flat()
export const mobileDestinations = mobileNames.map(name => destinations.find(item => item.name === name)!)
export const mobileMore = destinations.filter(item => !mobileNames.includes(item.name))

export const focusShortcut = 'F'
export const captureShortcut = 'Shift+N'
export const ideaComposerRequest = 'mission:focus-idea-composer'
export const accountShortcut = 'G O'
export const managementShortcut = 'G U'
export const managementRoute = { name: 'account', query: { tab: 'admin' } }
export const databaseShortcut = 'G D'
export const databaseURL = '/datenbank/'

export function afterLogin(router: Router, target: LocationQueryValue | LocationQueryValue[] | undefined, allowCapture = true) {
  if (typeof target === 'string' && /^\/(?!\/)/.test(target) && !target.includes('\\')) {
    const { name, params, query } = router.resolve(target)
    if (name === 'focus' || name === 'account' || name === 'search' || allowCapture && name === 'capture' || destinations.some(item => item.name === name)) {
      return { name: String(name), params, query }
    }
  }
  return { name: 'home' }
}

export function captureRoute(from: string, type?: 'idee') {
  return { name: 'capture', query: { zurueck: from === '/' ? undefined : from, typ: type } }
}

export function newTaskRoute(route: Pick<RouteLocationNormalizedLoaded, 'name' | 'query'>) {
  const name = String(route.name)
  return ['home', 'plan', 'inbox'].includes(name)
    ? { name, query: { ...route.query, aufgabe: undefined, neu: '1' } }
    : { name: 'inbox', query: { neu: '1' } }
}

export function focusRoute(from: string | symbol | null | undefined) {
  return from === 'home' ? todayFocusRoute() : { name: 'focus' }
}
