<script setup lang="ts">
import { textFilter } from '../../shared/textFilter'
import ModuleHeading from '../../shared/ui/ModuleHeading.vue'
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { Activity, CalendarPlus, ChevronDown, Crosshair, Pause, Pencil, Play, Plus, Trash2 } from '@lucide/vue'
import { api, account, usePageRead } from '../../app/session'
import { duration, timerLabel, timestamp, useAction, wallTime, type Entry, type Goal, type TimerStatus } from '../../shared/planner'
import { t } from '../../shared/i18n/language'
import EditorDialog from '../../shared/ui/EditorDialog.vue'
import EmptyState from '../../shared/ui/EmptyState.vue'
import OptionMenu from '../../shared/ui/OptionMenu.vue'
import { rankedActivities, type Choice } from './activities'

const router = useRouter()
const route = useRoute()
const read = usePageRead()
const { busy, error, run } = useAction()
const goals = ref<Goal[]>([])
const items = ref<Choice[]>([])
const status = ref<TimerStatus>()
const now = ref(Date.now())
const clock = computed(() => status.value?.startedAt
  ? timerLabel(Math.max(0, Math.floor((now.value - Date.parse(status.value.startedAt)) / 1000))) : '')
let ticker: ReturnType<typeof setInterval>
function refresh() {
  if (!document.hidden && !draft.value && !note.value) void run(load)
}
onMounted(() => {
  ticker = setInterval(() => { now.value = Date.now() }, 1000)
  document.addEventListener('visibilitychange', refresh)
})
onUnmounted(() => {
  clearInterval(ticker)
  document.removeEventListener('visibilitychange', refresh)
})
const zone = computed(() => account.value?.timezone ?? 'Europe/Berlin')
const ranked = computed(() => rankedActivities(items.value, zone.value))
const query = ref('')
const visible = computed(() => {
  if (!query.value.trim()) return ranked.value
  const matches = textFilter(query.value)
  return ranked.value.filter(item => matches(item.title))
})
const selected = computed(() => Number(route.query.id))
const entries = ref<Entry[]>()
const draft = ref<{ id: number; title: string; goalId: number | null }>()
const note = ref<{ id: number; text: string }>()
const goalOptions = computed(() => [{ value: null, label: 'Ohne Ziel' }, ...goals.value
  .filter(goal => !goal.shared && (!goal.archived || goal.id === draft.value?.goalId))
  .map(goal => ({ value: goal.id, label: goal.title, literal: true }))])

async function load() {
  const [choices, list, timer] = await Promise.all([read<Choice[]>('/tasks/options'), read<Goal[]>('/goals'), read<TimerStatus>('/focus/status')])
  items.value = choices ?? []
  goals.value = list ?? []
  status.value = timer
  await loadHistory()
}
async function loadHistory() {
  const id = selected.value
  if (!id) return
  const rows = await read<Entry[]>('/activities/history?id=' + id)
  if (selected.value === id) entries.value = rows ?? []
}
watch(selected, () => { entries.value = undefined; void loadHistory().catch(cause => { error.value = cause.message }) })
onMounted(() => run(load))

function create() {
  draft.value = { id: 0, title: '', goalId: null }
}
watch(() => route.query.neu, value => {
  if (route.name !== 'activities' || value !== '1') return
  create()
  void router.replace({ name: 'activities', query: { ...route.query, neu: undefined } })
}, { immediate: true })

function save(remove = false) {
  const data = draft.value
  if (!data || remove && !confirm(t('Aktivität löschen? Bisherige Buchungen bleiben erhalten.'))) return
  void run(async () => {
    if (remove) await api('/tasks/delete', { id: data.id })
    else await api('/tasks', { ...data, activity: true })
    draft.value = undefined
    if (!remove) query.value = ''
    await load()
  })
}
function toggle(item: Choice, focus = false) {
  void run(async () => {
    const timer = await read<TimerStatus>('/focus/status')
    if (timer.taskId !== item.id) {
      if (timer.entryId && !confirm(t('Laufenden Timer pausieren und wechseln?'))) return
      await api('/focus/start', { taskId: item.id, previous: timer.entryId ?? 0 })
    } else if (!focus) {
      await api('/focus/pause', { entryId: timer.entryId })
      const last = (await read<Entry[]>('/activities/history?id=' + item.id)).find(entry => entry.id === timer.entryId)
      if (last) note.value = { id: last.id, text: last.note }
    }
    if (focus) await router.push({ name: 'focus', query: { aufgabe: item.id } })
    else await load()
  })
}
function saveNote() {
  if (!note.value) return
  const { id, text } = note.value
  void run(async () => {
    await api('/log/note', { id, note: text })
    note.value = undefined
    await loadHistory()
  })
}
</script>

<template>
  <div class="page-heading product-heading">
    <ModuleHeading>{{ t('Aktivitäten') }}</ModuleHeading>
    <button class="primary action-button" @click="create"><Plus :size="17" />{{ t('Neue Aktivität') }}</button>
  </div>
  <EditorDialog v-if="draft" :title="t(draft.id ? 'Aktivität bearbeiten' : 'Neue Aktivität')" :busy="busy" :error="error"
                :disabled="!draft.title.trim()" :submit-label="t('Speichern')" @submit="save()" @close="draft = undefined; error = ''">
    <label class="field">{{ t('Titel') }}<input v-model="draft.title" autofocus required maxlength="240" :placeholder="t('z. B. Meeting')"></label>
    <div class="field"><span>{{ t('Ziel') }}</span><OptionMenu v-model="draft.goalId" :options="goalOptions" :label="t('Ziel')" /></div>
    <template #secondary><button v-if="draft.id" type="button" class="delete-link action-button" :disabled="busy" @click="save(true)"><Trash2 :size="16" />{{ t('Löschen') }}</button></template>
  </EditorDialog>
  <EditorDialog v-if="note" :title="t('Buchungsnotiz')" :submit-label="t('Speichern')" :busy="busy" :error="error" @submit="saveNote" @close="note = undefined">
    <textarea v-model="note.text" :aria-label="t('Buchungsnotiz')" autofocus rows="4" :placeholder="t('Was hast du gemacht?')" maxlength="4096"></textarea>
  </EditorDialog>
  <p v-if="error && !draft && !note" class="notice" role="alert">{{ t(error) }} <button class="secondary" @click="run(load)">{{ t('Neu laden') }}</button></p>
  <EmptyState v-if="!busy && !ranked.length" :icon="Activity" :title="t('Noch keine Aktivitäten')" :detail="t('Lege eine Aktivität an, um immer wieder Zeit darauf zu buchen.')" />
  <div v-else class="activity-list">
    <input v-if="ranked.length > 5 || query" v-model="query" type="search" :placeholder="t('Aktivitäten suchen')" :aria-label="t('Aktivitäten suchen')">
    <p v-if="query && !visible.length && !busy" role="status" class="muted">
      {{ t('Keine passenden Einträge.') }}
      <button class="secondary compact" @click="query = ''">{{ t('Filter zurücksetzen') }}</button>
    </p>
    <section v-for="item in visible" :key="item.id" class="panel activity" :class="{ live: status?.taskId === item.id }">
      <div class="activity-line">
        <button class="activity-title" :aria-expanded="selected === item.id" @click="router.replace({ query: { id: selected === item.id ? undefined : item.id } })">
          <ChevronDown :size="16" /><span><strong>{{ item.title }}</strong>
          <small>{{ goals.find(g => g.id === item.goalId)?.title || t('Ohne Ziel') }} · {{ item.count }} {{ t('Buchungen') }}
            <em v-if="status?.taskId === item.id"> · {{ clock }}</em>
            <em v-else-if="item.score"> · {{ t('Passend zur Uhrzeit') }}</em>
            <template v-else-if="item.last"> · {{ timestamp(item.recent[0]) }}</template>
          </small></span>
        </button>
        <div class="actions">
          <button class="secondary compact action-button" :disabled="busy" @click="toggle(item)"><Pause v-if="status?.taskId === item.id" :size="15" /><Play v-else :size="15" />{{ t(status?.taskId === item.id ? 'Pausieren' : 'Timer starten') }}</button>
          <button class="secondary compact action-button" :disabled="busy" @click="toggle(item, true)"><Crosshair :size="15" />{{ t('Fokus') }}</button>
          <RouterLink class="icon-button" :to="{ name: 'log', query: { aktivitaet: item.id } }" :title="t('Zeit nachtragen')" :aria-label="t('Zeit nachtragen')"><CalendarPlus :size="17" /></RouterLink>
          <button class="icon-button" :aria-label="t('Bearbeiten')" @click="draft = { id: item.id, title: item.title, goalId: item.goalId }"><Pencil :size="15" /></button>
        </div>
      </div>
      <div v-if="selected === item.id && entries" class="activity-history">
        <strong>{{ t('Buchungen') }} · {{ duration(entries.reduce((sum, entry) => sum + entry.seconds, 0)) }}</strong>
        <RouterLink v-for="entry in entries" :key="entry.id" :to="{ name: 'log', query: { tag: wallTime(entry.start, zone).slice(0,10), buchung: entry.id } }">
          <span>{{ timestamp(entry.start) }} – {{ timestamp(entry.end) }} · {{ entry.goalTitle || t('Ohne Ziel') }}<small>{{ entry.note }}</small></span>
          <strong>{{ duration(entry.seconds) }}</strong>
        </RouterLink>
      </div>
    </section>
  </div>
</template>

<style scoped>
.activity-list { display: grid; gap: .55rem; }
.activity { padding: .8rem 1rem; min-width: 0; }
.activity-line, .activity-history a { display: flex; justify-content: space-between; align-items: center; gap: .65rem; flex-wrap: wrap; }
.activity-title { display: flex; gap: .65rem; align-items: center; flex: 1 1 15rem; text-align: left; padding: 0; background: none; border: 0; overflow-wrap: anywhere; }
.activity-title svg { flex: none; transform: rotate(-90deg); }
.activity-title[aria-expanded=true] svg { transform: none; }
.activity small { display: block; color: var(--muted); font-weight: 400; margin-top: .22rem; white-space: pre-wrap; overflow-wrap: anywhere; }
.activity em { font-style: normal; color: var(--accent); }
.live { border-color: var(--accent); }
.activity-history { display: grid; margin: .85rem 0 0; font-size: .85rem; gap: .5rem; }
.activity-history a { padding-top: .55rem; border-top: 1px solid var(--line); color: inherit; text-decoration: none; }
.activity-history a:hover { color: var(--accent); }
@media (max-width: 34rem) {
  .activity { padding: .8rem; }
  .activity-line > .actions { width: 100%; justify-content: space-between; gap: .25rem; }
  .activity-line .icon-button { min-width: 2.75rem; min-height: 2.75rem; }
  .activity-history a { align-items: flex-start; }
  .activity-history a > span { flex: 1; min-width: 0; }
}
</style>
