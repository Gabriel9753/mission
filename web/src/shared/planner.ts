import { ref } from 'vue'
import { account } from '../app/session'
import { locale } from './i18n/language'

export type Goal = {
  id: number
  title: string
  color: string
  archived: boolean
  targetMinutes: number
  shared: boolean
  owner: boolean
  createdAt?: string | null
  lastTaskAt?: string | null
  weekSeconds?: number
}

export type Task = {
  activity?: boolean
  id: number
  title: string
  notes: string
  goalId: number | null
  day: string | null
  completedAt: string | null
  seriesId?: number | null
  seriesDay?: string | null
  color?: string | null
  archivedAt?: string | null
  createdAt?: string | null
}

export type Rule = {
  frequency: string; every: number; weekdays: number[]; end: string | null
  monthAtEnd: boolean; shortMonths: boolean; skipDates: string[]
}
export function newRule(): Rule {
  return { frequency: 'none', every: 1, weekdays: [], end: null, monthAtEnd: false, shortMonths: false, skipDates: [] }
}
export type PomodoroSound = 'soft' | 'bell' | 'wood' | 'glass' | 'chord' | 'off'
export type PomodoroSettings = { workMinutes: number; breakMinutes: number; sound: PomodoroSound }
export type PomodoroPhase = { id: number; kind: 'work' | 'break'; targetSeconds: number; elapsedMs: number; runningSince: string | null }
export type PomodoroState = PomodoroSettings & { enabled: boolean; phase: PomodoroPhase | null }
export type FocusState = { entryNote: string; task: Task | null; goalTitle: string | null; goalColor: string | null; entryId: number | null; startedAt: string | null; trackedSeconds: number; now: string; goalTarget: number; goalSeconds: number; goalRunning: boolean; weekEndsAt: string; pomodoro: PomodoroState | null }

export function focusSeconds(state: FocusState, elapsed: number) {
  const active = state.startedAt ? Math.max(0, (Date.parse(state.now) - Date.parse(state.startedAt)) / 1000 + elapsed) : 0
  return Math.floor(state.trackedSeconds + active)
}

export function timerLabel(seconds: number) {
  const parts = [Math.floor(seconds / 60) % 60, seconds % 60]
  if (seconds >= 3600) parts.unshift(Math.floor(seconds / 3600))
  return parts.map(part => String(part).padStart(2, '0')).join(':')
}
export type TimerStatus = { taskId: number | null; entryId: number | null; startedAt?: string | null }

export const tabTimer = ref('')
export function timerTitle(state: FocusState | undefined, elapsed: number) {
  if (!state?.entryId || !state.task) return ''
  const running = focusSeconds(state, elapsed)
  return timerLabel(running) + ' ' + Array.from(state.task.title.trim()).slice(0, 18).join('')
}
export const firstTodayGoalTask = ref<number>()

export function todayFocusRoute() {
  return { name: 'focus', query: firstTodayGoalTask.value ? { aufgabe: String(firstTodayGoalTask.value) } : {} }
}

export type Entry = { timed?: boolean; goalId?: number | null; activity: boolean; note: string; taskNote?: string; id: number; taskId: number; taskTitle: string; goalTitle: string | null; goalColor: string | null; start: string; end: string; seconds: number }
export type CalendarDay = { date: string; start: string; end: string; goalSeconds: number; otherSeconds: number }
export type TimeWindow = { mergeMinutes?: number; day: string; start: string; entries: Entry[]; running: Entry | null; days: CalendarDay[]; now: string; weekGoalSeconds?: number | null }

export function useAction() {
  const busy = ref(false)
  const error = ref('')
  async function run(action: () => Promise<unknown>) {
    if (busy.value) return
    busy.value = true
    error.value = ''
    try {
      await action()
    } catch (cause) {
      if (isAborted(cause)) return
      error.value = (cause as Error).message
    } finally {
      busy.value = false
    }
  }
  return { busy, error, run }
}

export function isAborted(cause: unknown) {
  return cause instanceof DOMException && cause.name === 'AbortError'
}

export function shiftDay(day: string, delta: number) {
  const date = new Date(day + 'T12:00:00Z')
  date.setUTCDate(date.getUTCDate() + delta)
  return date.toISOString().slice(0, 10)
}

export function weekStart(day: string) {
  const weekday = new Date(day + 'T12:00:00Z').getUTCDay()
  return shiftDay(day, -((weekday + 6) % 7))
}

const dayFormatters = new Map<string, Intl.DateTimeFormat>()
const wallFormatters = new Map<string, Intl.DateTimeFormat>()

function dayFormatter(options: Intl.DateTimeFormatOptions) {
  const language = locale()
  const key = language + JSON.stringify(options)
  let formatter = dayFormatters.get(key)
  if (!formatter) {
    formatter = new Intl.DateTimeFormat(language, { ...options, timeZone: 'UTC' })
    dayFormatters.set(key, formatter)
  }
  return formatter
}

export function dateLabel(day: string, options: Intl.DateTimeFormatOptions = { day: 'numeric', month: 'short' }) {
  return dayFormatter(options).format(new Date(day + 'T12:00:00Z'))
}

export function weekLabel(start: string) {
  const format = dayFormatter({ day: 'numeric', month: 'short', year: 'numeric' })
  return format.formatRange(new Date(start + 'T12:00:00Z'), new Date(shiftDay(start, 6) + 'T12:00:00Z'))
}

export function timestamp(value: string, zone = account.value?.timezone ?? 'Europe/Berlin') {
  return new Intl.DateTimeFormat(locale(), { timeZone: zone, dateStyle: 'medium', timeStyle: 'short' }).format(new Date(value))
}

export function orderBy(value: 'new' | 'old' | 'title', a: { createdAt?: string | null; title: string }, b: typeof a) {
  if (value === 'title') return a.title.localeCompare(b.title, locale(), { numeric: true, sensitivity: 'base' })
  if (!a.createdAt || !b.createdAt) return Number(!a.createdAt) - Number(!b.createdAt)
  return value === 'new' ? Date.parse(b.createdAt) - Date.parse(a.createdAt) : Date.parse(a.createdAt) - Date.parse(b.createdAt)
}

export function duration(seconds: number) {
  const minutes = Math.floor(seconds / 60)
  if (minutes === 0) return seconds === 0 ? '0 min' : '< 1 min'
  const hours = Math.floor(minutes / 60)
  if (!hours) return `${minutes} min`
  return minutes % 60 ? `${hours} h ${minutes % 60} min` : `${hours} h`
}

export function wallTime(iso: string, zone: string) {
  let formatter = wallFormatters.get(zone)
  if (!formatter) {
    formatter = new Intl.DateTimeFormat('sv-SE', {
      timeZone: zone, year: 'numeric', month: '2-digit', day: '2-digit',
      hour: '2-digit', minute: '2-digit', hourCycle: 'h23',
    })
    wallFormatters.set(zone, formatter)
  }
  const data = formatter.formatToParts(new Date(iso))
  const part = (name: string) => data.find(({ type }) => type === name)?.value
  return `${part('year')}-${part('month')}-${part('day')}T${part('hour')}:${part('minute')}`
}
