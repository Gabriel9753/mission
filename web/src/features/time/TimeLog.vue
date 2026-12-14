<script setup lang="ts">
import ModuleHeading from '../../shared/ui/ModuleHeading.vue'
import { bookingOptions, type Choice } from './activities'
import OptionMenu from '../../shared/ui/OptionMenu.vue'
import { t } from '../../shared/i18n/language'
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { CalendarClock, Clock3, List, Plus } from '@lucide/vue'
import { account, api, usePageRead } from '../../app/session'
import { dateLabel, duration, useAction, wallTime, type Entry, type TimeWindow } from '../../shared/planner'
import Timeline from './Timeline.vue'
import PeriodNav from './PeriodNav.vue'
import EditorDialog from '../../shared/ui/EditorDialog.vue'
import EmptyState from '../../shared/ui/EmptyState.vue'
import { usePeriodData, usePeriodRoute } from './periodView'

const route = useRoute()
const router = useRouter()
const read = usePageRead()
const log = ref<TimeWindow>()
const tasks = ref<Choice[]>([])
const options = useAction()
const optionsBusy = options.busy
const optionsError = options.error
const { active, day, period, selectDay, select } = usePeriodRoute()
const layout = computed(() => route.query.darstellung === 'liste' ? 'list' : 'timeline')
const zone = computed(() => account.value?.timezone ?? 'Europe/Berlin')
const { busy, error, run } = useAction()
type BookingPoint = { day: string; time: string; exact?: string }
const draft = ref<{ note?: string; taskId: number | null; start: BookingPoint; end: BookingPoint; original?: Entry }>()
const taskOptions = computed(() => {
  const data = draft.value
  const original = data?.original
  const options = bookingOptions(tasks.value, zone.value, data && localPoint(data.start))
  if (original && !options.some(task => task.value === original.taskId)) {
    options.push({ value: original.taskId, label: original.taskTitle, literal: true, group: original.activity ? 'Aktivitäten' : 'Aufgaben' })
  }
  return options
})
const deleted = ref<Entry[]>([])
const undoTimers = new Set<ReturnType<typeof setTimeout>>()
function remove(entry: Entry, undo = false) {
  void run(async () => {
    await api('/log/remove', { id: entry.id, undo })
    draft.value = undefined
    const dismiss = () => { deleted.value = deleted.value.filter(item => item.id !== entry.id) }
    if (undo) dismiss()
    else {
      deleted.value.push(entry)
      const timer = setTimeout(() => { dismiss(); undoTimers.delete(timer) }, 12000)
      undoTimers.add(timer)
    }
    await load()
  })
}
onUnmounted(() => undoTimers.forEach(timer => clearTimeout(timer)))

function bookRunning(entry: Entry) {
  editRange(Date.parse(entry.start), Date.now() + 3600000)
  if (draft.value) draft.value.taskId = entry.taskId
}
const timeline = ref<InstanceType<typeof Timeline>>()
const today = computed(() => log.value ? wallTime(log.value.now, zone.value).slice(0, 10) : '')
const jumpRequested = ref(false)
const total = computed(() => log.value?.entries.reduce((sum, item) => sum + item.seconds, 0) ?? 0)
const length = computed(() => {
  const data = draft.value
  if (!data || !data.start.day || !data.start.time || !data.end.day || !data.end.time) return null
  // Compare exact instants for existing or drawn ranges, including the repeated hour at the end of DST.
  const start = bookingValue(data.start)
  const end = bookingValue(data.end)
  const seconds = start.length > 16 && end.length > 16
    ? (Date.parse(end) - Date.parse(start)) / 1000
    : (Date.parse(localPoint(data.end) + 'Z') - Date.parse(localPoint(data.start) + 'Z')) / 1000
  return Number.isFinite(seconds) ? seconds : null
})

const { load, readError, switching } = usePeriodData<TimeWindow>(
  () => active.value ? `/log?period=${period.value}&day=${day.value}` : '',
  next => { log.value = next && { ...next, entries: next.entries ?? [] } },
)

function loadTaskOptions() {
  void options.run(async () => {
    tasks.value = (await read<Choice[]>('/tasks/options')) ?? []
  })
}

function localPoint(point: BookingPoint) { return point.day + 'T' + point.time }

function bookingValue(point: BookingPoint) {
  const local = localPoint(point)
  return point.exact && wallTime(point.exact, zone.value) === local ? point.exact : local
}

function bookingPoint(value: string, exact?: string): BookingPoint {
  return { day: value.slice(0, 10), time: value.slice(11, 16), exact }
}

function edit(entry?: Entry) {
  if (!entry) {
    const now = wallTime(new Date().toISOString(), zone.value).slice(0, 10)
    editDay(log.value?.day && log.value.day <= now ? log.value.day : now)
    return
  }
  error.value = ''
  draft.value = { taskId: entry.taskId, note: entry.note, start: bookingPoint(wallTime(entry.start, zone.value), entry.start),
    end: bookingPoint(wallTime(entry.end, zone.value), entry.end), original: entry }
  loadTaskOptions()
}

function editDay(day: string) {
  const now = Math.floor(Date.now() / 60_000) * 60_000
  const localNow = wallTime(new Date(now).toISOString(), zone.value)
  if (day > localNow.slice(0, 10)) return
  if (day === localNow.slice(0, 10)) {
    editRange(now - 30 * 60_000, now)
    return
  }
  error.value = ''
  draft.value = { taskId: null, start: bookingPoint(day + 'T09:00'), end: bookingPoint(day + 'T09:30') }
  loadTaskOptions()
}

function editRange(start: number, end: number) {
  const first = new Date(start).toISOString()
  const last = new Date(end).toISOString()
  error.value = ''
  draft.value = { taskId: null, start: bookingPoint(wallTime(first, zone.value), first), end: bookingPoint(wallTime(last, zone.value), last) }
  loadTaskOptions()
}

function startDayChanged(event: Event) {
  const data = draft.value
  if (!data) return
  const next = (event.target as HTMLInputElement).value
  if (data.end.day === data.start.day || data.end.day < next) data.end.day = next
  data.start.day = next
}

function endNow() {
  const now = new Date().toISOString()
  if (draft.value) draft.value.end = bookingPoint(wallTime(now, zone.value), now)
}

function endAfter(minutes: number) {
  const data = draft.value
  if (!data?.start.time || !data.start.day) return
  const start = bookingValue(data.start)
  const exact = start !== localPoint(data.start)
  const instant = Date.parse(exact ? start : start + 'Z')
  if (!Number.isFinite(instant)) return
  const next = new Date(instant + minutes * 60_000).toISOString()
  data.end = exact ? bookingPoint(wallTime(next, zone.value), next) : bookingPoint(next)
}

function selectPeriod(value: string) {
  jumpRequested.value = !value && layout.value === 'timeline'
  void selectDay(value)
}

watch([jumpRequested, day, switching, log, timeline], ([wanted, selected, loading, data, view]) => {
  if (!wanted || selected || loading || !view || !data?.days.some(item => item.date === today.value)) return
  jumpRequested.value = false
  view.jumpToNow()
}, { flush: 'post' })

function save() {
  const data = draft.value
  if (!data?.taskId || !length.value || length.value < 0) return
  const original = data.original
  const start = bookingValue(data.start)
  const end = bookingValue(data.end)
  const previousPath = route.fullPath
  void run(async () => {
    const payload = { id: original?.id ?? 0, taskId: data.taskId, start, end, note: data.note ?? '' }
    const result = await api<{ needsMerge: boolean } | undefined>('/log', payload)
    if (result?.needsMerge) {
      if (!confirm(t('Überlappende Buchungen zusammenführen? Der gesamte Zeitraum und alle Notizen bleiben erhalten. Ein betroffener Timer wird beendet.'))) return
      await api('/log', { ...payload, merge: true })
    }
    draft.value = undefined
    const startDay = data.start.day
    if (route.fullPath === previousPath && !log.value?.days.some(item => item.date === startDay)) await selectDay(startDay)
    else await load()
  })
}

function entryDate(instant: string) {
  const [day, time] = wallTime(instant, zone.value).split('T')
  return `${dateLabel(day)}, ${time}`
}

function editFromLink() {
  if (!active.value || switching.value || !log.value) return
  if (route.query.aktivitaet || route.query.neu === '1') {
    edit()
    if (draft.value && route.query.aktivitaet) draft.value.taskId = Number(route.query.aktivitaet)
    void router.replace({ name: 'log', query: { ...route.query, aktivitaet: undefined, neu: undefined } })
    return
  }
  if (!route.query.buchung) return
  const entry = log.value.entries.find(item => String(item.id) === route.query.buchung)
  if (entry) edit(entry)
  const query = { ...route.query }
  delete query.buchung
  void router.replace({ name: 'log', query })
}

watch([log, switching, () => route.query.buchung, () => route.query.aktivitaet, () => route.query.neu], editFromLink)
let refresh: ReturnType<typeof setInterval>
onMounted(() => {
  refresh = setInterval(() => {
    if (log.value?.running && !draft.value && !busy.value && !switching.value && !document.hidden) void load()
  }, 30000)
})
onUnmounted(() => clearInterval(refresh))
</script>

<template>
  <div class="calendar-controls">
  <div class="page-heading product-heading">
    <ModuleHeading>{{ t('Kalender') }}</ModuleHeading>
    <button class="primary action-button" :disabled="!log || switching" @click="edit()"><Plus :size="17" /> {{ t('Zeit nachtragen') }}</button>
  </div>
  <p v-if="(error || readError) && !draft" class="notice" role="alert">{{ t(error || readError) }} <button class="secondary" @click="error = ''; load()">{{ t('Neu laden') }}</button></p>
  <EditorDialog v-if="draft" class="booking-dialog" :title="draft.original ? t('Buchung bearbeiten') : t('Zeit nachtragen')" :busy="busy" :error="error"
                :submit-label="t('Buchung speichern')" :disabled="!draft.taskId || length == null || length <= 0" @submit="save" @close="draft = undefined; error = ''">
    <div class="field"><span>{{ t('Aufgabe oder Aktivität') }}</span>
      <OptionMenu v-model="draft.taskId" :label="t('Aufgabe oder Aktivität suchen')" :options="taskOptions" :placeholder="t('Aufgabe oder Aktivität suchen')" :disabled="busy" searchable autofocus />
    </div>
    <p v-if="optionsError" class="notice" role="alert">{{ t(optionsError) }} <button type="button" class="secondary compact" @click="loadTaskOptions">{{ t('Erneut laden') }}</button></p>
    <p v-else-if="optionsBusy && !tasks.length" class="muted hint" role="status">{{ t('Aufgaben werden geladen …') }}</p>
    <p v-else-if="!tasks.length && !draft.original" class="muted hint">{{ t('Lege zuerst eine Aufgabe oder Aktivität an.') }}</p>
    <fieldset class="booking-window" :disabled="busy">
      <legend class="sr-only">{{ t('Zeitraum') }}</legend>
      <div class="booking-window-heading">
        <span><Clock3 :size="16" aria-hidden="true" />{{ t('Zeitraum') }}</span>
        <output v-if="length != null && length > 0">{{ duration(length) }}</output>
      </div>
      <div class="booking-grid">
        <span>{{ t('Beginn') }}</span>
        <input :value="draft.start.day" type="date" :max="today || undefined" :aria-label="t('Startdatum')" required @input="startDayChanged">
        <input v-model="draft.start.time" type="time" :aria-label="t('Startzeit')" required>
        <span>{{ t('Ende') }}</span>
        <input v-model="draft.end.day" type="date" :min="draft.start.day || undefined" :aria-label="t('Enddatum')" required>
        <input v-model="draft.end.time" type="time" :aria-label="t('Endzeit')" required>
      </div>
      <div class="booking-window-footer">
        <div class="actions booking-durations" :aria-label="t('Dauer wählen')">
          <button v-for="minutes in [15, 30, 60]" :key="minutes" type="button" class="secondary compact"
                  :aria-pressed="length === minutes * 60" :disabled="!draft.start.day || !draft.start.time" @click="endAfter(minutes)">{{ duration(minutes * 60) }}</button>
          <button type="button" class="secondary compact" :aria-label="t('Ende auf jetzt setzen')" :title="t('Ende auf jetzt setzen')" @click="endNow">{{ t('Jetzt') }}</button>
        </div>
        <span class="muted">{{ zone }}</span>
      </div>
      <p v-if="length != null && length <= 0" class="booking-invalid" role="status">{{ t('Das Ende muss nach dem Start liegen.') }}</p>
    </fieldset>
    <label class="field">{{ t('Buchungsnotiz') }}<textarea v-model="draft.note" rows="2" :disabled="busy" maxlength="4096" :placeholder="t('Was hast du gemacht?')"></textarea></label>
    <template #secondary><button v-if="draft.original" type="button" class="delete-link" :disabled="busy" @click="remove(draft.original)">{{ t('Löschen') }}</button></template>
  </EditorDialog>
  <button v-if="log?.running" type="button" class="secondary compact" @click="bookRunning(log.running)">{{ log.running.taskTitle }} · {{ t('Endzeit festlegen') }}</button>
  <Teleport to="body">
    <div v-if="deleted.length" class="undo-stack" role="status">
      <div v-for="item in deleted" :key="item.id" class="panel actions">{{ t('Buchung gelöscht') }} · {{ item.taskTitle }}
        <button class="secondary compact" :disabled="busy" @click="remove(item, true)">{{ t('Rückgängig') }}</button>
      </div>
    </div>
  </Teleport>
  <div v-if="log" class="plan-toolbar calendar-toolbar">
    <PeriodNav :day="day || today" :loading="switching"
               :step="period === 'week' ? 7 : 1" :current-label="t('Heute')" :busy="busy" @change="selectPeriod" />
    <div class="actions">
      <div class="segmented" :aria-label="t('Zeitraum')">
        <button :aria-pressed="period === 'day'" :disabled="busy" @click="select({ ansicht: 'tag' })">{{ t('Tag') }}</button>
        <button :aria-pressed="period === 'week'" :disabled="busy" @click="select({ ansicht: 'woche' })">{{ t('Woche') }}</button>
      </div>
      <div class="segmented" :aria-label="t('Kalenderdarstellung')">
        <button :aria-pressed="layout === 'timeline'" class="action-button" :aria-label="t('Zeitachse')" :title="t('Zeitachse')" @click="select({ darstellung: undefined })"><CalendarClock :size="16" /></button>
        <button :aria-pressed="layout === 'list'" class="action-button" :aria-label="t('Buchungen')" :title="t('Buchungen')" @click="select({ darstellung: 'liste' })"><List :size="16" /></button>
      </div>
      <span class="time-total">{{ duration(total) }}</span>
    </div>
  </div>
  </div>
  <Timeline v-if="layout === 'timeline' && log" ref="timeline" :window="log" :zone="zone" :inert="switching" bookable
            @select="edit" @book-day="editDay" @book-range="editRange" />
  <ul v-else-if="log?.entries.length" class="panel rows calendar-list" :inert="switching">
    <li v-for="item in log.entries" :key="item.id">
      <div>
        <strong>{{ item.taskTitle }}</strong>
        <p v-if="item.note">{{ item.note }}</p>
        <p class="muted">{{ entryDate(item.start) }} – {{ entryDate(item.end) }} · {{ item.goalTitle || t('Ohne Ziel') }}</p>
      </div>
      <div class="actions"><strong>{{ duration(item.seconds) }}</strong><button class="secondary" @click="edit(item)">{{ t('Bearbeiten') }}</button></div>
    </li>
  </ul>
  <div v-else-if="log" class="calendar-list"><EmptyState :icon="CalendarClock" :title="t('Keine Zeitbuchungen')" :detail="t('Für diesen Zeitraum gibt es keine abgeschlossenen Buchungen.')" /></div>
  <p v-else-if="!error && !readError" class="calendar-list" role="status">{{ t('Buchungen werden geladen …') }}</p>
</template>

<style scoped>
.undo-stack { position: fixed; bottom: calc(5rem + env(safe-area-inset-bottom)); left: 50%; transform: translateX(-50%); z-index: 99; width: min(94vw, 32rem); }
.undo-stack .panel { padding: .8rem 1rem; box-shadow: 0 .4rem 1.5rem #0003; justify-content: space-between; overflow-wrap: anywhere; }
.booking-dialog { width: min(36rem, calc(100vw - 1.4rem)); }
.booking-dialog :deep(.settings-body) { gap: .8rem; }
.booking-dialog :deep(.option-menu-searchable > input) { min-height: 2.85rem; }
.booking-window { min-inline-size: 0; margin: .15rem 0 0; padding: .72rem .8rem .8rem; border: 1px solid var(--line); border-radius: .7rem; background: color-mix(in srgb, var(--surface-raised), var(--surface) 50%); }
.booking-window-heading, .booking-window-heading > span, .booking-window-footer { display: flex; align-items: center; gap: .5rem; }
.booking-window-heading { justify-content: space-between; min-height: 1.7rem; margin-block-end: .65rem; font-size: .83rem; font-weight: 640; }
.booking-window-heading svg { color: var(--accent); }
.booking-window-heading output { padding: .18rem .46rem; border: 1px solid color-mix(in srgb, var(--accent) 30%, var(--line)); border-radius: .38rem; color: var(--accent); font-variant-numeric: tabular-nums; }
.booking-grid { display: grid; grid-template-columns: minmax(3.2rem, auto) minmax(0, 1.45fr) minmax(0, 1fr); align-items: center; gap: .45rem .6rem; }
.booking-grid > span { color: var(--muted); font-size: .78rem; }
.booking-grid input { width: 100%; min-width: 0; }
.booking-window-footer { justify-content: space-between; flex-wrap: wrap; margin-block-start: .65rem; font-size: .73rem; }
.booking-durations { gap: .25rem; }
.booking-durations [aria-pressed=true] { border-color: var(--accent); color: var(--accent); }
.booking-invalid { margin-block-start: .5rem; color: var(--danger-ink); font-size: .77rem; }
@media (max-width: 42rem) { .booking-dialog { width: 100%; } }
@media (max-width: 25rem) {
  .booking-window { padding-inline: .55rem; }
  .booking-grid { grid-template-columns: minmax(0, 1.4fr) minmax(0, 1fr); }
  .booking-grid > span { grid-column: 1 / -1; }
}
</style>
