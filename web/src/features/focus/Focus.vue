<script setup lang="ts">
import { t } from '../../shared/i18n/language'
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { onBeforeRouteLeave, RouterLink, useRouter, useRoute } from 'vue-router'
import { Minimize2, ArrowLeft, Check, Coffee, NotebookPen, Pause, Play, RotateCcw, Timer } from '@lucide/vue'
import { account, api, usePageRead } from '../../app/session'
import OptionMenu from '../../shared/ui/OptionMenu.vue'
import { bookingOptions, type Choice } from '../time/activities'
import { timerTitle, tabTimer, duration, focusSeconds, timerLabel, useAction, type FocusState, type PomodoroSettings, type PomodoroSound } from '../../shared/planner'
import { focusModulePreferences } from '../../shared/focusModules'
import FocusDock from './FocusDock.vue'
import FocusCapture from './FocusCapture.vue'
import FocusChecklist from './FocusChecklist.vue'
import FocusPomodoro from './FocusPomodoro.vue'
import FocusRadio from './FocusRadio.vue'
import FocusTree from './FocusTree.vue'
import { PomodoroSignal } from './pomodoroSignal'

const focus = ref<FocusState>()
const read = usePageRead()
const router = useRouter()
const choices = ref<Choice[]>([])
const switchOptions = computed(() => bookingOptions(choices.value.filter(item => item.focusable && item.id !== focus.value?.task?.id), account.value?.timezone ?? 'Europe/Berlin'))
let keepRunning = false
function background() {
  if (!focus.value?.entryId || leaving.value || busy.value) return
  keepRunning = true
  void router.push({ name: 'home' }).finally(() => { keepRunning = false })
}
function switchTo(id?: number | null) {
  if (!id || busy.value || leaving.value) return
  mutation = run(async () => {
    await flushNotes()
    if (focus.value?.entryId) {
      update(await api<FocusState>('/focus/start', { taskId: id, previous: focus.value.entryId }))
    } else await load(id)
    await router.replace({ name: 'focus', query: { aufgabe: id } })
  })
}
const initialTask = Number(useRoute().query.aufgabe)
const elapsed = ref(0)
const baseline = ref(0)
const { busy, error, run } = useAction()
const notes = ref('')
const notesStatus = ref('')
const notesError = ref('')
const resetFeedback = ref(0)
const leaving = ref(false)
const signal = new PomodoroSignal()
let syncedNotes = ''
let noteTarget: { id: number; entry: boolean } | undefined
let pendingNotes: Promise<void> | undefined
let noteTimer: ReturnType<typeof setTimeout>
let mutation: Promise<void> | undefined
let clock: ReturnType<typeof setInterval>
let refresh: ReturnType<typeof setInterval>

let pausing = false
function tick() {
  if (!pausing) elapsed.value = (performance.now() - baseline.value) / 1000
}
// Activities have no lifetime counter. Preserve work from this focus session
// across pauses, including intervals filtered out by the minimum duration.
let sessionSeconds = 0
function update(next: FocusState, pausedAt?: number) {
  const prior = focus.value
  if (prior?.task?.id !== next.task?.id) sessionSeconds = 0
  else if (pausedAt !== undefined && !next.entryId) {
    sessionSeconds = Math.max(0, pausedAt - next.trackedSeconds)
  }
  if (sessionSeconds) next = { ...next, trackedSeconds: next.trackedSeconds + sessionSeconds }
  const entry = !!next.task?.activity
  const id = entry ? next.entryId : next.task?.id
  if (id !== noteTarget?.id || entry !== noteTarget?.entry || notes.value === syncedNotes && !pendingNotes) {
    noteTarget = id ? { id, entry } : undefined
    notesError.value = ''
    syncedNotes = notes.value = next.task?.activity ? next.entryNote : next.task?.notes ?? ''
    notesStatus.value = ''
  }
  focus.value = next
  baseline.value = performance.now()
  tick()
}

async function load(preferredTask = focus.value?.task?.id) {
  const query = preferredTask
    ? '?taskId=' + preferredTask
    : preferredTask === undefined && Number.isSafeInteger(initialTask) && initialTask > 0 ? '?taskId=' + initialTask : ''
  update(await read<FocusState>('/focus' + query))
}
const seconds = computed(() => focus.value ? focusSeconds(focus.value, elapsed.value) : 0)
const time = computed(() => timerLabel(seconds.value))
watch(() => timerTitle(focus.value, elapsed.value), value => { tabTimer.value = value }, { immediate: true })
const modules = computed(() => focusModulePreferences(account.value?.focusModules)
  .filter(module => module.visible && (module.id !== 'notes' || focus.value?.task && !focus.value.task.activity)
    && (module.id !== 'checklist' || !focus.value?.task?.activity)))
const pomodoro = computed(() => focus.value?.pomodoro)
const phase = computed(() => pomodoro.value?.enabled ? pomodoro.value.phase : null)
const onBreak = computed(() => phase.value?.kind === 'break')
const phaseRemaining = computed(() => {
  const active = phase.value
  if (!active || !focus.value) return null
  const running = active.runningSince ? Math.max(0, (Date.parse(focus.value.now) - Date.parse(active.runningSince)) / 1000 + elapsed.value) : 0
  return active.targetSeconds - active.elapsedMs / 1000 - running
})
const phaseTime = computed(() => {
  const left = phaseRemaining.value ?? 0
  return left > 0 ? timerLabel(Math.ceil(left)) : '+' + timerLabel(Math.floor(-left))
})
const phaseLabel = computed(() => t(onBreak.value ? 'Pomodoro-Pause' : 'Pomodoro-Arbeit'))
const overtime = computed(() => phaseRemaining.value !== null && phaseRemaining.value <= 0)
const phaseStatus = computed(() => {
  if (!phase.value) return ''
  if (overtime.value) return t(onBreak.value ? 'Pausenziel erreicht' : 'Arbeitsziel erreicht')
  return phase.value.runningSince ? duration(phase.value.targetSeconds) : t('Pausiert')
})
const primaryAction = computed(() => {
  if (onBreak.value) return 'Pause beenden'
  if (focus.value?.entryId) return 'Pausieren'
  if (pomodoro.value?.enabled && !phase.value) return 'Pomodoro starten'
  return focus.value?.trackedSeconds || phase.value ? 'Fortsetzen' : 'Timer starten'
})
let lastSignal: number | undefined
watch([() => phase.value?.id, phaseRemaining], ([id, left], [previousID, previous]) => {
  if (id && id === previousID && id !== lastSignal && left != null && left <= 0 && previous != null && previous > 0) {
    lastSignal = id
    signal.play(pomodoro.value?.sound ?? 'off')
  }
})

function armSignal() {
  if (pomodoro.value?.enabled && pomodoro.value.sound !== 'off') void signal.arm().catch(() => {})
}

function previewSignal(sound: PomodoroSound) {
  void signal.arm().then(() => signal.play(sound)).catch(() => {})
}

type PomodoroAction = { action: 'enable'; enabled: boolean } | ({ action: 'settings' } & PomodoroSettings) | { action: 'break' | 'reset'; phaseId: number }

function changePomodoro(change: PomodoroAction) {
  const task = focus.value?.task
  if (!task || busy.value || leaving.value) return
  if ((change.action === 'enable' && change.enabled && pomodoro.value?.sound !== 'off') ||
      (change.action === 'settings' && change.sound !== 'off')) void signal.arm().catch(() => {})
  mutation = run(async () => {
    const pausedAt = change.action === 'break' ? seconds.value : undefined
    await flushNotes()
    update(await api<FocusState>('/focus/pomodoro', { taskId: task.id, ...change }), pausedAt)
    if (change.action === 'reset') resetFeedback.value++
  })
}

const goalProgress = computed(() => {
  const state = focus.value
  if (!state?.goalTarget) return 0
  const left = Math.max(0, (Date.parse(state.weekEndsAt) - Date.parse(state.now)) / 1000)
  return (state.goalSeconds + (state.goalRunning ? Math.min(elapsed.value, left) : 0)) / (state.goalTarget * 60)
})

function toggle() {
  const state = focus.value
  if (!state?.task || busy.value || leaving.value) return
  armSignal()
  mutation = run(async () => {
    const pausedAt = state.entryId ? seconds.value : undefined
    pausing = !!state.entryId
    try {
      await flushNotes()
      const next = await api<FocusState>(
        state.entryId ? '/focus/pause' : '/focus/start',
        state.entryId ? { entryId: state.entryId } : { taskId: state.task!.id },
      )
      update(next, pausedAt)
    } finally {
      pausing = false
      tick()
    }
  })
}

function complete() {
  const task = focus.value?.task
  if (!task || task.activity || leaving.value) return
  mutation = run(async () => {
    await flushNotes()
    await api('/tasks/complete', { id: task.id, complete: true })
    choices.value = choices.value.filter(item => item.id !== task.id)
    await load(0)
  })
}

async function flushNotes() {
  clearTimeout(noteTimer)
  const target = noteTarget
  if (!target) return
  const { id, entry } = target
  try {
    do {
      if (!pendingNotes && syncedNotes !== notes.value) {
        const text = notes.value
        notesStatus.value = 'Speichert …'
        const request = entry ? api('/log/note', { id, note: text }) : api('/tasks/notes', { id, notes: text })
        pendingNotes = request.then(() => {
          syncedNotes = text
          notesStatus.value = 'Gespeichert'
          notesError.value = ''
        }).finally(() => { pendingNotes = undefined })
      }
      if (pendingNotes) await pendingNotes
    } while (noteTarget === target && syncedNotes !== notes.value)
  } catch (cause) {
    notesError.value = (cause as Error).message
    notesStatus.value = ''
    throw cause
  }
}

function scheduleNoteSave() {
  notesStatus.value = ''
  clearTimeout(noteTimer)
  noteTimer = setTimeout(() => { void flushNotes().catch(() => {}) }, 500)
}

function onVisible() {
  if (!document.hidden && !busy.value && !leaving.value && !pendingNotes && syncedNotes === notes.value) void run(load)
}
function shortcut(event: KeyboardEvent) {
  if (event.defaultPrevented || event.isComposing || document.querySelector('dialog[open]')) return
  if (event.target instanceof Element && event.target.closest('.focus-dock-panel')) return
  if (event.code === 'KeyB' && !event.repeat && !event.altKey && !event.metaKey && !event.ctrlKey &&
      !(event.target instanceof Element && event.target.closest('input, textarea, select, [contenteditable]'))) {
    event.preventDefault()
    background()
  }
  if (event.code === 'Space' && !event.repeat && !event.isComposing &&
      !event.ctrlKey && !event.metaKey && !event.altKey && !event.shiftKey &&
      !(event.target instanceof Element && event.target.closest('input, textarea, select, button, a[href], summary, [contenteditable]'))) {
    event.preventDefault()
    toggle()
  }
  if (event.key === 'Enter' && (event.ctrlKey || event.metaKey) && !(event.target instanceof HTMLTextAreaElement)) {
    event.preventDefault()
    complete()
  }
}

onBeforeRouteLeave(async () => {
  if (!account.value) return true
  if (leaving.value) return false
  leaving.value = true
  try {
    await mutation
    await flushNotes()
    if (keepRunning) return true
    await api('/focus/leave', {})
    if (focus.value?.entryId) {
      const state = focus.value
      update({ ...state, entryId: null, startedAt: null, trackedSeconds: seconds.value })
    }
    return true
  } catch (cause) {
    if (!account.value) return true
    error.value = (cause as Error).message
    return false
  } finally { leaving.value = false }
})

onMounted(() => {
  void run(async () => {
    await load()
    choices.value = await read<Choice[]>('/tasks/options') ?? []
  })
  clock = setInterval(tick, 250)
  refresh = setInterval(onVisible, 15000)
  document.addEventListener('visibilitychange', onVisible)
  window.addEventListener('keydown', shortcut)
})
onUnmounted(() => {
  tabTimer.value = ''
  clearInterval(clock)
  clearInterval(refresh)
  clearTimeout(noteTimer)
  document.removeEventListener('visibilitychange', onVisible)
  window.removeEventListener('keydown', shortcut)
  signal.close()
})
</script>

<template>
  <div class="focus-page" @pointerdown="armSignal" @keydown="armSignal">
    <header class="focus-topbar">
      <RouterLink class="button action-button focus-back" :to="{ name: 'home' }" aria-keyshortcuts="F"><ArrowLeft :size="17" /> {{ t('Heute') }} <kbd aria-hidden="true">F</kbd></RouterLink>
      <aside v-if="modules.length" class="focus-tools" :data-many-tools="modules.length >= 4 || undefined" :aria-label="t('Fokuswerkzeuge')">
        <template v-for="module in modules" :key="module.id">
          <FocusDock v-if="module.id === 'notes'" :label="t('Aufgabennotiz')">
            <template #icon><NotebookPen :size="17" /></template>
            <textarea v-model="notes" class="focus-note-field" :aria-label="t('Aufgabennotiz schreiben')" :placeholder="t('Gedanken zur Aufgabe …')" rows="5" maxlength="4096" spellcheck="true"
                      @input="scheduleNoteSave" @blur="flushNotes().catch(() => {})" @keydown.ctrl.enter.prevent.stop="flushNotes().catch(() => {})" @keydown.meta.enter.prevent.stop="flushNotes().catch(() => {})"></textarea>
            <small class="focus-note-status" :class="{ 'focus-note-error': notesError }" role="status">{{ t(notesError || notesStatus) }}</small>
          </FocusDock>
          <FocusRadio v-else-if="module.id === 'audio'" />
          <FocusPomodoro v-else-if="module.id === 'pomodoro'" :key="'pomodoro-' + focus?.task?.id" :state="pomodoro ?? undefined" :busy="busy || leaving" :loading="!focus && !error"
                         @enable="enabled => changePomodoro({ action: 'enable', enabled })"
                         @save="settings => changePomodoro({ action: 'settings', ...settings })" @preview="previewSignal" />
          <FocusChecklist v-else-if="module.id === 'checklist'" :key="'steps-' + focus?.task?.id" :task-id="focus?.task?.id" />
          <FocusCapture v-else-if="module.id === 'capture'" />
        </template>
      </aside>
    </header>
    <div v-if="focus" class="actions focus-switch">
      <OptionMenu v-if="switchOptions.length" :model-value="null" searchable :options="switchOptions" :disabled="busy || leaving"
        :label="t('Aufgabe oder Aktivität wechseln')" :placeholder="t('Aufgabe oder Aktivität wechseln')" @update:model-value="switchTo" />
      <button v-if="focus.entryId" class="action-button focus-background" :title="t('Weiterlaufen lassen')" aria-keyshortcuts="B" :disabled="busy || leaving" @click="background"><Minimize2 :size="16" />{{ t('Im Hintergrund') }} <kbd>B</kbd></button>
    </div>
    <span class="sr-only" role="status"><span v-if="resetFeedback" :key="resetFeedback">{{ t('Pomodoro-Phase zurückgesetzt.') }}</span></span>
    <p v-if="error" class="notice" role="alert">{{ t(error) }} <button class="secondary" @click="run(load)">{{ t('Neu laden') }}</button></p>
    <div v-if="focus" class="focus-stage" :class="{ 'with-tree': focus.goalTarget && focus.task?.goalId && account?.focusTree }">
    <section v-if="focus.task" :class="['focus-panel', 'goal-' + (focus.goalColor ?? 'neutral')]">
      <div class="focus-task">
        <p v-if="focus.goalTitle" class="goal-label">{{ focus.goalTitle }}</p>
        <h1>{{ focus.task.title }}</h1>
      </div>
      <div class="focus-instrument" :class="{ 'is-running': focus.entryId, 'is-on-break': onBreak }">
        <div class="timer" role="timer" :aria-label="t('Erfasste Zeit')">{{ time }}</div>
        <div class="focus-status" role="status"><span aria-hidden="true"></span>{{ error ? t('Zuletzt bestätigter Stand') : onBreak ? t('In der Pause') : focus.entryId ? t('In Arbeit') : focus.trackedSeconds || phase ? t('Pausiert') : t('Bereit') }}</div>
      </div>
      <section v-if="phase && phaseRemaining != null" class="pomodoro-phase" :class="{ 'pomodoro-overtime': overtime, 'pomodoro-break': onBreak }" :aria-label="phaseLabel">
        <div class="pomodoro-phase-line">
          <div class="pomodoro-phase-identity">
            <span class="pomodoro-phase-icon" aria-hidden="true"><Coffee v-if="onBreak" :size="17" /><Timer v-else :size="17" /></span>
            <div class="pomodoro-phase-copy"><strong>{{ phaseLabel }}</strong><small class="pomodoro-phase-hint" role="status">{{ phaseStatus }}</small></div>
          </div>
          <div class="pomodoro-phase-end">
            <span class="pomodoro-countdown" role="timer" :aria-label="t(overtime ? 'Überzogen' : 'Verbleibende Zeit')">{{ phaseTime }}</span>
            <button type="button" class="icon-button pomodoro-reset" :aria-disabled="busy || leaving"
                    :aria-label="t('Pomodoro-Phase zurücksetzen')" :title="t('Pomodoro-Phase zurücksetzen')"
                    @click="changePomodoro({ action: 'reset', phaseId: phase.id })"><RotateCcw :size="16" aria-hidden="true" /></button>
          </div>
        </div>
        <progress :max="phase.targetSeconds" :value="Math.min(phase.targetSeconds, phase.targetSeconds - phaseRemaining)" :aria-label="t('Fortschritt der Phase')"></progress>
      </section>
      <div class="actions focus-controls">
        <button type="button" :class="[phase?.kind === 'work' && overtime ? 'secondary' : 'primary', 'action-button']" :disabled="busy || leaving"
                aria-keyshortcuts="Space" :title="t('Leertaste')" @click="toggle"><Pause v-if="focus.entryId" :size="18" /><Play v-else :size="18" /> {{ t(primaryAction) }}</button>
        <button v-if="phase?.kind === 'work'" type="button" class="action-button" :class="overtime ? 'primary' : 'secondary'"
                :disabled="busy || leaving" @click="changePomodoro({ action: 'break', phaseId: phase.id })"><Coffee :size="18" />{{ t('Pause beginnen') }}</button>
        <button v-if="!focus.task.activity" type="button" class="secondary action-button focus-finish-action" :disabled="busy || leaving" aria-keyshortcuts="Control+Enter Meta+Enter" :title="t('Strg / ⌘') + ' + Enter'" @click="complete"><Check :size="18" /> {{ t('Erledigen') }}</button>
      </div>
      <div v-if="focus.task.activity && focus.entryId" class="field booking-note">
        <textarea v-model="notes" rows="2" maxlength="4096" :aria-label="t('Buchungsnotiz')" :placeholder="t('Was hast du gemacht?')" :disabled="busy || leaving"
          @input="scheduleNoteSave" @blur="flushNotes().catch(() => {})"></textarea>
        <small role="status">{{ t(notesError || notesStatus) }}</small>
      </div>
    </section>
    <section v-else class="focus-panel focus-empty">
      <Check :size="35" />
      <h1>{{ t('Keine offene Aufgabe') }}</h1>
      <div class="actions">
        <RouterLink class="button primary" :to="{ name: 'home', query: { neu: '1' } }">{{ t('Aufgabe für heute erstellen') }}</RouterLink>
        <RouterLink class="button secondary" :to="{ name: 'home' }">{{ t('Zum Tagesplan') }}</RouterLink>
      </div>
    </section>
    <FocusTree v-if="focus.goalTarget && focus.task?.goalId && account?.focusTree" :progress="goalProgress"
      :summary="focus.goalTitle + ' · ' + duration(focus.goalTarget * 60 * goalProgress) + t(' von ') + duration(focus.goalTarget * 60)" />
    </div>
    <p v-else-if="!error" role="status">{{ t('Lädt …') }}</p>
  </div>
</template>

<style scoped>
.focus-switch { justify-content: center; margin-top: .8rem; flex-wrap: wrap; }
.focus-switch :deep(input) { width: 100%; font-size: .88rem; }
.focus-switch :deep(.option-menu) { width: min(19rem, 100%); }
.focus-background { background: transparent; color: var(--muted); border: 1px solid var(--line); font-size: .84rem; min-height: 2.45rem; }
.focus-background:hover { background: var(--surface-raised); color: var(--ink); }
.focus-background kbd { border: 1px solid var(--line); border-radius: .25rem; padding: .05rem .3rem; font-size: .7rem; }
@media (max-width: 36rem) {
  .focus-switch :deep(input) { font-size: 1rem; }
  .focus-background kbd { display: none; }
  .focus-background { width: min(19rem, 100%); justify-content: center; }
}
.booking-note { width: min(26rem, 100%); margin-inline: auto; }
.booking-note small { color: var(--muted); }
</style>
