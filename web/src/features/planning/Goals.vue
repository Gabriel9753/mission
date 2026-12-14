<script setup lang="ts">
import ModuleHeading from '../../shared/ui/ModuleHeading.vue'
import OptionMenu from '../../shared/ui/OptionMenu.vue'
import { locale, t } from '../../shared/i18n/language'
import { computed, nextTick, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ArchiveRestore, ArrowDownWideNarrow, CalendarPlus, Check, ChevronRight, Circle, Flag, ListFilter, Plus, Search, Settings2, Trash2, Users } from '@lucide/vue'
import { api, usePageRead } from '../../app/session'
import { dateLabel, duration, useAction, type Goal, type Task } from '../../shared/planner'
import type { Choice } from '../time/activities'
import TeamGoal from './TeamGoal.vue'
import TaskSettings from './TaskSettings.vue'
import EditorDialog from '../../shared/ui/EditorDialog.vue'
import EmptyState from '../../shared/ui/EmptyState.vue'
import CreatedStamp from '../../shared/ui/CreatedStamp.vue'
import ColorPicker from '../../shared/ui/ColorPicker.vue'
import TaskTitleInput from './TaskTitleInput.vue'
import { recordTaskTitle } from './taskSuggestions'

const unassigned = ref<Choice[]>([])
const dragging = ref<number>()
const over = ref<number>()
async function loadUnassigned() {
  const choices = await read<Choice[]>('/tasks/options')
  unassigned.value = (choices ?? []).filter(item => item.open && !item.goalId && !item.activity)
}
function assign(goal: Goal, id?: number | null) {
  dragging.value = over.value = undefined
  if (!id || goal.shared || goal.archived) return
  void run(async () => {
    await api('/tasks/assign', { taskId: id, goalId: goal.id })
    unassigned.value = unassigned.value.filter(task => task.id !== id)
    if (selected.value === goal.id) await loadTasks(goal.id)
  })
}
const goals = ref<Goal[]>([])
const query = ref('')
const kind = ref<'' | 'personal' | 'shared'>('')
const kinds = [
  { value: '', label: 'Alle Ziele' }, { value: 'personal', label: 'Persönlich' }, { value: 'shared', label: 'Gemeinsam' },
] as const
const sort = ref<'new' | 'title' | 'target' | 'tracked'>('new')
const sortOptions = [
  { value: 'new', label: 'Neueste zuerst' },
  { value: 'title', label: 'Nach Titel' },
  { value: 'target', label: 'Höchstes Pensum' },
  { value: 'tracked', label: 'Meiste Zeit diese Woche' },
] as const
const term = computed(() => query.value.trim().toLocaleLowerCase(locale()))
const matchedGoals = computed(() => goals.value.filter(goal =>
  (!kind.value || goal.shared === (kind.value === 'shared')) && goal.title.toLocaleLowerCase(locale()).includes(term.value),
).sort((a, b) => {
  if (sort.value === 'title') return a.title.localeCompare(b.title, locale(), { sensitivity: 'base', numeric: true }) || b.id - a.id
  if (sort.value === 'target') return b.targetMinutes - a.targetMinutes || b.id - a.id
  if (sort.value === 'tracked') return (b.weekSeconds ?? 0) - (a.weekSeconds ?? 0) || b.id - a.id
  return Date.parse(b.createdAt ?? '') - Date.parse(a.createdAt ?? '') || b.id - a.id
}))
const archivedCount = computed(() => matchedGoals.value.filter(goal => goal.archived).length)
const read = usePageRead()
const route = useRoute()
const router = useRouter()
const draft = ref<Goal>()
const selectedGoal = computed(() => goals.value.find(goal => goal.id === Number(route.query.ziel)))
const selected = computed(() => selectedGoal.value?.id)
const goalTasks = ref<{ today: string; tasks: Task[] }>()
const activeTasks = computed(() => goalTasks.value?.tasks.filter(task => !task.completedAt && !task.activity) ?? [])
const completedTasks = computed(() => goalTasks.value?.tasks.filter(task => task.completedAt) ?? [])
const taskProblem = ref('')
const quickTitle = ref('')
const taskDraft = ref<Task>()
const hours = ref(0)
const { busy, error, run } = useAction()
const deleteDialog = ref<HTMLDialogElement>()
let taskRead = 0

async function load() {
  const [list] = await Promise.all([read<Goal[]>('/goals?progress=1'), loadUnassigned()])
  goals.value = list ?? []
}

function progress(goal: Goal) {
  return Math.min(goal.weekSeconds ?? 0, goal.targetMinutes * 60)
}

function edit(goal?: Goal) {
  error.value = ''
  draft.value = goal ? { ...goal } : { id: 0, title: '', color: 'green', targetMinutes: 0, archived: false, shared: false, owner: true }
  hours.value = goal ? Number((goal.targetMinutes / 60).toFixed(4)) : 0
}

watch(() => route.query.neu, value => {
  if (route.name !== 'goals' || value !== '1') return
  edit()
  void router.replace({ name: 'goals', query: { ...route.query, neu: undefined } })
}, { immediate: true })

function save() {
  const goal = draft.value
  if (!goal) return
  void run(async () => {
    const targetMinutes = Math.round(hours.value * 60)
    let id = goal.id
    if (goal.owner) ({ id } = await api<{ id: number }>('/goals', { ...goal, targetMinutes }))
    else await api('/goals/target', { goalId: id, targetMinutes })
    draft.value = undefined
    await load()
    if (!goal.id) {
      query.value = ''
      kind.value = ''
      await router.push({ name: 'goals', query: { ...route.query, ziel: String(id) } })
      await nextTick()
      document.getElementById('goal-toggle-' + id)?.focus()
    }
  })
}

function archive(goal: Goal) {
  void run(async () => {
    await api('/goals', { ...goal, archived: !goal.archived })
    await load()
  })
}

function deleteGoal() {
  const goal = draft.value
  if (!goal?.id) return
  void run(async () => {
    await api('/goals/delete', { id: goal.id })
    if (selected.value === goal.id) await router.replace({ name: 'goals', query: { ...route.query, ziel: undefined } })
    deleteDialog.value?.close()
    draft.value = undefined
    await load()
  })
}

async function loadTasks(goal: number) {
  const version = ++taskRead
  taskProblem.value = ''
  try {
    const data = await read<{ today: string; tasks: Task[] }>('/goals/tasks?id=' + goal)
    if (version === taskRead && selected.value === goal) goalTasks.value = { ...data, tasks: data.tasks ?? [] }
  } catch (cause) {
    if (version === taskRead && selected.value === goal) taskProblem.value = (cause as Error).message
  }
}

function showGoal(goal: Goal) {
  void router.push({ name: 'goals', query: { ...route.query, ziel: selected.value === goal.id ? undefined : String(goal.id) } })
}

watch([selected, () => selectedGoal.value?.shared], ([id, shared]) => {
  taskRead++
  goalTasks.value = undefined
  taskProblem.value = ''
  quickTitle.value = ''
  taskDraft.value = undefined
  if (id && !shared) void loadTasks(id)
})

function addTask(goal: Goal) {
  const title = quickTitle.value.trim()
  if (!title) return
  void run(async () => {
    await api('/tasks', { title, goalId: goal.id })
    recordTaskTitle(title)
    if (selected.value === goal.id) {
      if (quickTitle.value.trim() === title) quickTitle.value = ''
      await loadTasks(goal.id)
    }
    await nextTick()
    if (selected.value === goal.id && document.activeElement === document.body) document.getElementById('goal-task-input-' + goal.id)?.focus()
  })
}

function updateTask(task: Task, action: 'complete' | 'today' | 'save' | 'delete') {
  const goal = selected.value
  if (!goal) return
  void run(async () => {
    if (action === 'complete') await api('/tasks/complete', { id: task.id, complete: !task.completedAt })
    else if (action === 'today' && goalTasks.value) await api('/tasks/move', { id: task.id, day: goalTasks.value.today })
    else if (action === 'save') await api('/tasks', { ...task, day: task.day || null })
    else if (action === 'delete') await api('/tasks/delete', { id: task.id })
    taskDraft.value = undefined
    if (selected.value === goal) await loadTasks(goal)
  })
}

onMounted(() => run(load))
</script>

<template>
  <div class="goals-page">
  <div class="page-heading product-heading">
    <ModuleHeading>{{ t('Ziele') }}</ModuleHeading>
    <div class="actions">
      <button type="button" class="primary action-button" :disabled="busy" @click="edit()"><Plus :size="17" /> {{ t('Neues Ziel') }}</button>
    </div>
  </div>
  <div v-if="goals.length" class="capture-toolbar goals-toolbar">
    <label class="history-search"><Search :size="16" aria-hidden="true" />
      <input v-model="query" type="search" maxlength="120" :placeholder="t('Ziele durchsuchen')" :aria-label="t('Ziele durchsuchen')">
    </label>
    <div class="actions">
      <OptionMenu v-model="kind" :label="t('Ziele filtern')" :options="kinds" :icon="ListFilter" />
      <OptionMenu v-model="sort" :label="t('Ziele sortieren')" :options="sortOptions" :icon="ArrowDownWideNarrow" />
    </div>
  </div>
  <p v-if="error && !taskDraft && !draft" class="notice" role="alert">{{ t(error) }} <button class="secondary" @click="run(load)">{{ t('Neu laden') }}</button></p>
  <EditorDialog v-if="draft" :title="!draft.id ? t('Neues Ziel') : draft.owner ? t('Ziel bearbeiten') : t('Wochenpensum bearbeiten')"
                :busy="busy" :error="error" :submit-label="draft.id ? t('Speichern') : t('Ziel erstellen')"
                @submit="save" @close="draft = undefined; error = ''">
    <label v-if="draft.owner" class="field settings-title">{{ t('Titel') }}<input v-model="draft.title" autofocus required maxlength="120"></label>
    <div class="form-row">
      <ColorPicker v-if="draft.owner" v-model="draft.color" />
      <label class="field">{{ t('Wochenpensum in Stunden') }}<input v-model.number="hours" type="number" required min="0" max="168" step="any"></label>
    </div>
    <label v-if="!draft.id" class="inline-field"><input v-model="draft.shared" type="checkbox"> {{ t('Gemeinsames Ziel') }}</label>
    <template #secondary><button v-if="draft.owner && draft.id" type="button" class="delete-link action-button" :disabled="busy" @click="error = ''; deleteDialog?.showModal()"><Trash2 :size="16" /> {{ t('Ziel löschen') }}</button></template>
  </EditorDialog>
  <dialog ref="deleteDialog" class="task-settings settings-confirm panel" aria-labelledby="delete-goal-heading" @cancel="busy && $event.preventDefault()">
    <div class="settings-layout">
      <header class="settings-header"><h2 id="delete-goal-heading">{{ t('Ziel löschen?') }}</h2></header>
      <div class="settings-body">
        <strong>{{ draft?.title }}</strong>
        <p class="muted">{{ t('Aufgaben verlieren die Zielzuordnung und bleiben bei den zuständigen Personen. Zeitbuchungen bleiben im Logbuch.') }}</p>
        <p v-if="draft?.shared" class="muted">{{ t('Unzugewiesene Teamaufgaben werden aus der Planung entfernt.') }}</p>
        <p v-if="error" class="notice" role="alert">{{ t(error) }}</p>
      </div>
      <footer class="settings-footer">
        <button type="button" class="secondary" autofocus :disabled="busy" @click="deleteDialog?.close()">{{ t('Abbrechen') }}</button>
        <button type="button" class="danger-button" :disabled="busy" @click="deleteGoal">{{ t('Ziel löschen') }}</button>
      </footer>
    </div>
  </dialog>
  <EmptyState v-if="!goals.length && !busy && !error" :icon="Flag" :title="t('Noch keine Ziele')" :detail="t('Lege ein Ziel an, um Aufgaben und Arbeitszeit damit zu verbinden.')" />
  <EmptyState v-else-if="goals.length && !matchedGoals.length" :icon="Search" :title="t('Keine passenden Ziele.')">
    <button type="button" class="secondary compact" @click="query = ''; kind = ''">{{ t('Filter zurücksetzen') }}</button>
  </EmptyState>
  <details v-if="unassigned.length && kind !== 'shared'" class="unassigned">
    <summary>{{ t('Aufgaben ohne Ziel') }} · {{ unassigned.length }}</summary>
    <p class="hint">{{ t('Ziehe eine Aufgabe auf ein persönliches Ziel oder wähle sie im geöffneten Ziel aus.') }}</p>
    <div class="actions">
      <button v-for="task in unassigned"  :key="task.id" draggable="true" class="secondary compact"
        @dragstart="dragging = task.id; $event.dataTransfer?.setData('text/plain', task.title)"
        @dragend="dragging = over = undefined"
        @click="selectedGoal && !selectedGoal.archived && !selectedGoal.shared && assign(selectedGoal, task.id)">
        {{ task.title }}
      </button>
    </div>
  </details>
  <template v-for="archived in [false, true]" :key="String(archived)">
    <component :is="archived ? 'details' : 'div'" v-if="matchedGoals.some(goal => goal.archived === archived)" :class="{ 'done-group goal-archive': archived }"
               :open="archived && (selectedGoal?.archived || !!term) ? true : undefined">
    <summary v-if="archived" class="done-label"><ChevronRight :size="14" /> {{ t('Abgeschlossene Ziele (') }}{{ archivedCount }})</summary>
    <ul class="goal-grid goal-roster" :aria-label="t(archived ? 'Abgeschlossene Ziele' : 'Aktive Ziele')">
      <li v-for="goal in matchedGoals.filter(item => item.archived === archived)" :key="goal.id"
          @dragover.prevent="over = dragging && !goal.shared && !goal.archived ? goal.id : undefined"
          @drop.prevent="assign(goal, dragging)" :data-drop="over === goal.id || undefined"
          :class="['goal-row', 'goal-' + goal.color, { 'is-expanded': selected === goal.id }]">
        <div class="goal-row-main creation-row">
          <button :id="'goal-toggle-' + goal.id" type="button" class="goal-row-toggle creation-heading" :aria-expanded="selected === goal.id"
                  :aria-controls="selected === goal.id ? 'goal-panel-' + goal.id : undefined" @click="showGoal(goal)">
            <ChevronRight :size="16" aria-hidden="true" />
            <CreatedStamp :value="goal.createdAt" aria-hidden="true" />
            <span class="goal-name">
              <strong>{{ goal.title }}</strong>
              <small v-if="goal.shared"><Users :size="13" aria-hidden="true" />{{ t('Gemeinsam') }}</small>
            </span>
          </button>
          <div v-if="!archived && (goal.targetMinutes || goal.weekSeconds)" class="goal-week" :title="t('Diese Woche')">
            <span>{{ duration(goal.weekSeconds ?? 0) }}<span v-if="goal.targetMinutes" class="muted"> / {{ duration(goal.targetMinutes * 60) }}</span></span>
            <progress v-if="goal.targetMinutes" :value="progress(goal)" :max="goal.targetMinutes * 60" :aria-label="t('Wochenpensum')"></progress>
            <span v-else class="muted">{{ t('Diese Woche') }}</span>
          </div>
          <div class="actions goal-row-actions">
            <button type="button" class="icon-button" :disabled="busy" :title="goal.owner ? t('Ziel bearbeiten') : t('Wochenpensum bearbeiten')" :aria-label="(goal.owner ? t('Ziel bearbeiten: ') : t('Wochenpensum bearbeiten: ')) + goal.title" @click="edit(goal)"><Settings2 :size="17" /></button>
            <button v-if="goal.owner" type="button" class="icon-button" :disabled="busy" :title="archived ? t('Wieder öffnen') : t('Abschließen')"
                    :aria-label="(archived ? t('Ziel wieder öffnen: ') : t('Ziel abschließen: ')) + goal.title" @click="archive(goal)"><ArchiveRestore v-if="archived" :size="17" /><Check v-else :size="17" /></button>
          </div>
        </div>
        <TeamGoal v-if="selected === goal.id && goal.shared" :id="'goal-panel-' + goal.id" :goal="goal" />
        <div v-else-if="selected === goal.id" :id="'goal-panel-' + goal.id" class="goal-task-pane">
          <OptionMenu v-if="!archived && unassigned.length" searchable :model-value="null" :label="t('Bestehende Aufgabe zuordnen')"
            :placeholder="t('Bestehende Aufgabe zuordnen')" :disabled="busy"
            :options="unassigned.map(task => ({ value: task.id, label: task.title, literal: true }))" @update:model-value="assign(goal, $event)" />
          <RouterLink v-for="item in goalTasks?.tasks.filter(item => item.activity)" :key="item.id" class="button secondary compact"
            :to="{ name: 'activities', query: { id: item.id } }">{{ t('Aktivität') }} · {{ item.title }}</RouterLink>
          <form v-if="!archived" class="quick-add" @submit.prevent="addTask(goal)">
            <Plus :size="16" />
            <TaskTitleInput :id="'goal-task-input-' + goal.id" v-model="quickTitle" :placeholder="t('Aufgabe zu diesem Ziel erfassen')" :aria-label="t('Aufgabe zu diesem Ziel erfassen')" />
            <button class="icon-button" :disabled="busy || !quickTitle.trim()" :aria-label="t('Aufgabe hinzufügen')"><Plus :size="17" /></button>
          </form>
          <p v-if="taskProblem" class="notice goal-task-problem" role="alert">{{ t(taskProblem) }} <button type="button" class="secondary compact" @click="loadTasks(goal.id)">{{ t('Neu laden') }}</button></p>
          <p v-if="goalTasks && !goalTasks.tasks.length" class="muted empty-tasks">{{ t('Diesem Ziel sind keine Aufgaben zugeordnet.') }}</p>
          <template v-for="done in [false, true]" :key="String(done)">
            <component :is="done ? 'details' : 'div'" v-if="(done ? completedTasks : activeTasks).length" :class="{ 'done-group': done }">
              <summary v-if="done" class="done-label"><ChevronRight :size="14" /> {{ t('Erledigt') }} ({{ completedTasks.length }})</summary>
              <ul class="goal-task-list">
                <li v-for="task in done ? completedTasks : activeTasks" :key="task.id" class="creation-row">
                  <div class="creation-heading goal-task-main">
                    <button type="button" class="icon-button" :disabled="busy" :aria-label="t(done ? 'Wieder öffnen' : 'Erledigen')" @click="updateTask(task, 'complete')"><Check v-if="done" :size="16" /><Circle v-else :size="16" /></button>
                    <CreatedStamp :value="task.createdAt" />
                    <button type="button" class="text-button" :class="{ 'goal-task-done': done }" @click="taskDraft = { ...task }; error = ''">{{ task.title }}</button>
                  </div>
                  <button v-if="!task.day && !done" type="button" class="icon-button" :disabled="busy" :aria-label="t('Heute einplanen')" :title="t('Heute einplanen')" @click="updateTask(task, 'today')"><CalendarPlus :size="15" /></button>
                  <time v-else-if="task.day" class="muted" :datetime="task.day">{{ dateLabel(task.day) }}</time>
                </li>
              </ul>
            </component>
          </template>
          <p v-if="!goalTasks && !taskProblem" class="muted empty-tasks" role="status">{{ t('Aufgaben werden geladen …') }}</p>
        </div>
      </li>
    </ul>
    </component>
  </template>
  <TaskSettings v-if="taskDraft" v-model:title="taskDraft.title" v-model:notes="taskDraft.notes" :created-at="taskDraft.createdAt"
                existing :completed="!!taskDraft.completedAt" :recurring="!!taskDraft.seriesId" deletable :busy="busy" :error="error"
                @close="taskDraft = undefined; error = ''" @save="updateTask(taskDraft, 'save')" @delete="updateTask(taskDraft, 'delete')">
    <label class="field">{{ t('Geplant für') }}<input v-model="taskDraft.day" type="date"></label>
  </TaskSettings>
  </div>
</template>

<style scoped>
.unassigned { margin-block: 1rem; color: var(--muted); font-size: .85rem; }
.unassigned summary { cursor: pointer; }
.unassigned .actions { margin-top: .5rem; flex-wrap: wrap; max-height: 10rem; overflow: auto; }
.unassigned button { cursor: grab; }
.goal-row[data-drop] { outline: 2px solid var(--accent); }
</style>
