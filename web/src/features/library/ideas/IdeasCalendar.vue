<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { ArrowUpRight, CalendarDays, ChevronLeft, ChevronRight } from '@lucide/vue'
import { RouterLink, useRoute } from 'vue-router'
import { locale, t } from '../../../shared/i18n/language'
import { dateLabel, shiftDay, wallTime, weekStart } from '../../../shared/planner'
import { account, api } from '../../../app/session'

type DayCount = { day: string; count: number }
type CalendarEntry = { id: number; title: string; createdAt: string; archived: boolean }
type CalendarPage = { entries: CalendarEntry[] | null; more: boolean }

const props = defineProps<{ revision?: number; collection: string }>()
const route = useRoute()
const zone = computed(() => account.value?.timezone ?? 'Europe/Berlin')
const today = computed(() => wallTime(new Date().toISOString(), zone.value).slice(0, 10))
const month = ref(today.value.slice(0, 7))
const selected = ref<string | null>(today.value)
const cursor = ref(today.value)
const table = ref<HTMLTableElement>()
const dayCounts = ref<DayCount[]>([])
const countByDay = computed(() => new Map(dayCounts.value.map(({ day, count }) => [day, count])))
const total = computed(() => dayCounts.value.reduce((sum, day) => sum + day.count, 0))
const monthBusy = ref(false)
const monthError = ref('')
const monthRetry = ref(0)
const entries = ref<CalendarEntry[]>([])
const more = ref(false)
const dayBusy = ref(false)
const dayError = ref('')
let dayRequest: AbortController | undefined

const weekdays = computed(() => Array.from({ length: 7 }, (_, index) => {
  const date = '2024-01-0' + (index + 1)
  return { short: dateLabel(date, { weekday: 'short' }).replace(/\.$/, ''), full: dateLabel(date, { weekday: 'long' }) }
}))
const weeks = computed(() => {
  const first = weekStart(month.value + '-01')
  const end = shiftMonth(month.value, 1)
  const result: string[][] = []
  for (let week = first; week.slice(0, 7) < end; week = shiftDay(week, 7)) {
    result.push(Array.from({ length: 7 }, (_, index) => shiftDay(week, index)))
  }
  return result
})

function shiftMonth(value: string, delta: number) {
  const date = new Date(value + '-01T12:00:00Z')
  date.setUTCMonth(date.getUTCMonth() + delta)
  return date.toISOString().slice(0, 7)
}

function setMonth(value: string) {
  if (value < '0001-01' || value > '9998-12') return
  month.value = value
  const initial = today.value.startsWith(value) ? today.value : null
  selected.value = initial
  cursor.value = initial ?? value + '-01'
}

function choose(day: string) {
  selected.value = day
  cursor.value = day
}

function describeCount(count: number) {
  return count.toLocaleString(locale()) + ' ' + t(count === 1 ? 'Idee' : 'Ideen')
}

function longDay(day: string) {
  return dateLabel(day, { weekday: 'long', month: 'long', day: 'numeric', year: 'numeric' })
}

async function moveFocus(event: KeyboardEvent, day: string) {
  const moves: Record<string, number> = { ArrowLeft: -1, ArrowRight: 1, ArrowUp: -7, ArrowDown: 7 }
  const delta = moves[event.key]
  if (delta === undefined) return
  event.preventDefault()
  const next = shiftDay(day, delta)
  if (next < '0001-01-01' || next > '9998-12-31') return
  if (next.slice(0, 7) !== month.value) setMonth(next.slice(0, 7))
  cursor.value = next
  await nextTick()
  table.value?.querySelector<HTMLButtonElement>('[data-day="' + next + '"]')?.focus()
}

watch([month, zone, () => props.revision, monthRetry], ([value], previous, cleanup) => {
  if (value !== previous?.[0]) dayCounts.value = []
  const request = new AbortController()
  cleanup(() => request.abort())
  monthBusy.value = true
  monthError.value = ''
  void api<DayCount[] | null>('/ideas/calendar?month=' + value + '&collection=' + props.collection, undefined, request.signal)
    .then(data => { if (!request.signal.aborted) dayCounts.value = data ?? [] })
    .catch(cause => { if (!request.signal.aborted) monthError.value = (cause as Error).message })
    .finally(() => { if (!request.signal.aborted) monthBusy.value = false })
}, { immediate: true })

async function loadDay(append = false) {
  dayRequest?.abort()
  const day = selected.value
  dayError.value = ''
  if (!append) {
    more.value = false
    entries.value = []
  }
  if (!day) {
    dayBusy.value = false
    return
  }
  const request = new AbortController()
  dayRequest = request
  dayBusy.value = true
  const offset = append ? entries.value.length : 0
  try {
    const data = await api<CalendarPage>('/ideas/calendar?day=' + day + '&offset=' + offset + '&collection=' + props.collection, undefined, request.signal)
    if (request.signal.aborted) return
    entries.value = append ? [...entries.value, ...(data.entries ?? [])] : data.entries ?? []
    more.value = data.more
  } catch (cause) {
    if (!request.signal.aborted) dayError.value = (cause as Error).message
  } finally {
    if (!request.signal.aborted) dayBusy.value = false
  }
}

watch([selected, zone, () => props.revision], () => { void loadDay() }, { immediate: true })
onBeforeUnmount(() => dayRequest?.abort())
</script>

<template>
  <section class="idea-calendar panel" :aria-label="t('Ideen-Kalender')">
    <div class="idea-calendar-month">
      <header class="idea-calendar-heading">
        <div>
          <h2 aria-live="polite">{{ dateLabel(month + '-01', { month: 'long', year: 'numeric' }) }}</h2>
          <p v-if="!monthBusy && !monthError">{{ describeCount(total) }}</p>
        </div>
        <div class="idea-calendar-navigation">
          <button type="button" class="secondary compact" @click="setMonth(today.slice(0, 7))">{{ t('Heute') }}</button>
          <div class="idea-calendar-arrows">
            <button type="button" class="icon-button" :title="t('Vorheriger Monat')" :aria-label="t('Vorheriger Monat')"
                    :disabled="month === '0001-01'" @click="setMonth(shiftMonth(month, -1))"><ChevronLeft :size="17" /></button>
            <button type="button" class="icon-button" :title="t('Nächster Monat')" :aria-label="t('Nächster Monat')"
                    :disabled="month === '9998-12'" @click="setMonth(shiftMonth(month, 1))"><ChevronRight :size="17" /></button>
          </div>
        </div>
      </header>

      <div v-if="monthError" class="idea-calendar-alert" role="alert">
        <p>{{ t(monthError) }}</p><button type="button" class="secondary compact" @click="monthRetry++">{{ t('Erneut versuchen') }}</button>
      </div>
      <table ref="table" class="idea-calendar-days" :aria-label="t('Ideen pro Tag')" :aria-busy="monthBusy">
        <thead>
          <tr><th v-for="weekday in weekdays" :key="weekday.full" scope="col" :aria-label="weekday.full">{{ weekday.short }}</th></tr>
        </thead>
        <tbody>
          <tr v-for="week in weeks" :key="week[0]">
            <td v-for="day in week" :key="day">
              <button v-if="day.startsWith(month)" type="button" class="idea-calendar-day" :data-day="day"
                      :data-level="Math.min(countByDay.get(day) ?? 0, 4)" :tabindex="cursor === day ? 0 : -1"
                      :aria-current="day === today ? 'date' : undefined" :aria-pressed="selected === day"
                      :aria-label="longDay(day) + ', ' + describeCount(countByDay.get(day) ?? 0)"
                      @click="choose(day)" @keydown="moveFocus($event, day)">
                <span>{{ Number(day.slice(-2)) }}</span>
                <span v-if="countByDay.get(day)" class="idea-calendar-count" aria-hidden="true">{{ countByDay.get(day) }}</span>
              </button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <div class="idea-calendar-agenda" :aria-busy="dayBusy">
      <header>
        <CalendarDays :size="16" aria-hidden="true" />
        <h3>{{ selected ? dateLabel(selected, { weekday: 'long', month: 'long', day: 'numeric' }) : t('Ideen pro Tag') }}</h3>
      </header>
      <div v-if="dayError" class="idea-calendar-alert" role="alert">
        <p>{{ t(dayError) }}</p><button type="button" class="secondary compact" @click="loadDay(!!entries.length)">{{ t('Erneut versuchen') }}</button>
      </div>
      <ul v-if="entries.length">
        <li v-for="entry in entries" :key="entry.id">
          <RouterLink :to="{ name: 'ideas', query: { ...route.query, idee: entry.id } }">
            <time :datetime="entry.createdAt">{{ wallTime(entry.createdAt, zone).slice(-5) }}</time>
            <span>
              <strong>{{ entry.title.replace(/^#{1,6}\s+/, '') || t('Idee') }}</strong>
              <small v-if="entry.archived">{{ t('Archiviert') }}</small>
            </span>
            <ArrowUpRight :size="15" aria-hidden="true" />
          </RouterLink>
        </li>
      </ul>
      <p v-else-if="!dayError" role="status">{{ t(dayBusy ? 'Lädt …' : selected ? 'An diesem Tag wurden keine Ideen erfasst.' : 'Wähle einen Tag im Kalender aus.') }}</p>
      <button v-if="more" type="button" class="secondary compact" :disabled="dayBusy" @click="loadDay(true)">{{ t('Mehr anzeigen') }}</button>
    </div>
  </section>
</template>

<style scoped>
.idea-calendar {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 1.15rem;
  padding: clamp(.65rem, 2vw, 1.25rem);
  margin-block: .8rem 1rem;
  align-items: start;
}
.idea-calendar-heading, .idea-calendar-navigation, .idea-calendar-arrows, .idea-calendar-agenda header {
  display: flex;
  align-items: center;
  gap: .45rem;
}
.idea-calendar-heading { justify-content: space-between; flex-wrap: wrap; margin-block-end: .6rem; }
.idea-calendar-heading h2, .idea-calendar-agenda h3 { margin: 0; font-size: .99rem; font-weight: 690; }
.idea-calendar-heading p, .idea-calendar-agenda p { margin: .2rem 0 0; color: var(--muted); font-size: .8rem; }
.idea-calendar-navigation .compact { min-height: 2rem; }
.idea-calendar-arrows .icon-button { min-width: 2rem; min-height: 2rem; }
.idea-calendar-days { width: 100%; table-layout: fixed; border-collapse: separate; border-spacing: .22rem; }
.idea-calendar-days th {
  padding-block: .2rem .3rem;
  color: var(--muted);
  font-size: .72rem;
  font-weight: 550;
  text-align: center;
}
.idea-calendar-days td { padding: 0; }
.idea-calendar-day {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: .1rem;
  width: 100%;
  min-height: 2.5rem;
  padding-inline: clamp(.22rem, .7vw, .48rem);
  border: 1px solid var(--line);
  border-radius: .45rem;
  background: var(--background);
  text-align: start;
  font-size: .8rem;
  font-weight: 560;
  font-variant-numeric: tabular-nums;
}
.idea-calendar-day[data-level="1"] { background: color-mix(in srgb, var(--accent) 10%, var(--background)); }
.idea-calendar-day[data-level="2"] { background: color-mix(in srgb, var(--accent) 16%, var(--background)); }
.idea-calendar-day[data-level="3"] { background: color-mix(in srgb, var(--accent) 22%, var(--background)); }
.idea-calendar-day[data-level="4"] { background: color-mix(in srgb, var(--accent) 27%, var(--background)); }
.idea-calendar-day[aria-current="date"] { font-weight: 760; }
.idea-calendar-day[aria-pressed="true"], .idea-calendar-day:hover { border-color: var(--accent); }
.idea-calendar-day[aria-pressed="true"] { box-shadow: inset 0 0 0 1px var(--accent); }
.idea-calendar-count { font-size: .65rem; color: var(--accent); min-width: 0; overflow: hidden; text-overflow: ellipsis; }
.idea-calendar-agenda {
  min-width: 0;
  min-height: 5rem;
  padding-block-start: .76rem;
  border-block-start: 1px solid var(--line);
}
.idea-calendar-agenda header { margin-block: .15rem .65rem; }
.idea-calendar-agenda header svg { color: var(--accent); flex: none; }
.idea-calendar-agenda ul { list-style: none; padding: 0; margin: 0 0 .55rem; }
.idea-calendar-agenda a {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) auto;
  align-items: start;
  gap: .62rem;
  min-height: 2.65rem;
  padding: .58rem .25rem;
  border-radius: .45rem;
  color: var(--ink);
  text-decoration: none;
  font-size: .85rem;
}
.idea-calendar-agenda a:hover { background: var(--surface-hover); }
.idea-calendar-agenda a span { display: grid; overflow-wrap: anywhere; }
.idea-calendar-agenda a strong { font-weight: 590; }
.idea-calendar-agenda time, .idea-calendar-agenda small, .idea-calendar-agenda a svg { color: var(--muted); font-size: .72rem; }
.idea-calendar-alert { display: grid; justify-items: start; gap: .45rem; color: var(--danger-ink); padding-block: .45rem; }
@media (max-width: 31rem) {
  .idea-calendar { gap: .85rem; }
  .idea-calendar-days { border-spacing: .14rem; }
  .idea-calendar-day { justify-content: center; flex-direction: column; min-height: 2.6rem; line-height: 1.05; }
  .idea-calendar-count { font-size: .61rem; }
}
</style>
