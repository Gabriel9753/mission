import { dateLabel, wallTime, type Task } from '../../shared/planner'

export type Choice = Pick<Task, 'id' | 'title' | 'day' | 'goalId'> & {
  activity: boolean
  focusable: boolean
  open: boolean
  count: number
  recent: string[]
}

// Compare local clock times, including across daylight saving changes.
// Multiple starts on the same day count only once toward a weekly pattern.
export function rankedActivities(items: Choice[], zone: string, local = wallTime(new Date().toISOString(), zone)) {
  const target = new Date(local + 'Z')
  const minutes = (d: Date) => d.getUTCHours() * 60 + d.getUTCMinutes()
  const ranked = items.filter(item => item.activity && item.open).map(item => {
    const matches = new Map<string, number>()
    for (const iso of item.recent) {
      const time = wallTime(iso, zone)
      const date = new Date(time + 'Z')
      const diff = Math.abs(minutes(date) - minutes(target))
      if (date.getUTCDay() !== target.getUTCDay() || diff > 120) continue
      const day = time.slice(0, 10)
      const weeks = Math.abs(target.getTime() - date.getTime()) / 604800000
      matches.set(day, Math.max(matches.get(day) ?? 0, (1 - diff / 180) * 0.94 ** weeks))
    }
    const score = matches.size < 2 ? 0 : [...matches.values()].reduce((a, b) => a + b, 0)
    return { ...item, score, last: Date.parse(item.recent[0] ?? '') || 0 }
  }).sort((a, b) => b.score - a.score || b.last - a.last || a.title.localeCompare(b.title))
  // Keep the three most recently used after weekly matches, then prefer frequent activities.
  const first = ranked.filter(item => item.score > 0).length + 3
  return [...ranked.slice(0, first), ...ranked.slice(first).sort((a, b) => b.count - a.count || b.last - a.last)]
}

export function bookingOptions(items: Choice[], zone: string, local?: string) {
  const activities = rankedActivities(items, zone, local)
  const day = local?.slice(0, 10)
  const tasks = items.filter(item => !item.activity)
  return [
    ...activities.map(item => ({ value: item.id, label: item.title, literal: true,
      group: item.score ? 'Passend zur Uhrzeit' : 'Aktivitäten' })),
    ...tasks.sort((a, b) => Number(b.day === day) - Number(a.day === day)).map(item => ({
      value: item.id, label: item.title + (item.day ? ' · ' + dateLabel(item.day) : ''), literal: true,
      group: item.day === day ? 'Für diesen Tag geplant' : 'Aufgaben',
    })),
  ]
}
