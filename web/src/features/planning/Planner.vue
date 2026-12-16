<script setup lang="ts">
import ModuleHeading from '../../shared/ui/ModuleHeading.vue'
import OptionMenu from '../../shared/ui/OptionMenu.vue'
import { t } from '../../shared/i18n/language'
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { Archive, ArrowDown, ArrowRight, ArrowUp, ArrowUpRight, CalendarDays, Check, CheckCheck, ChevronRight, Circle, Ellipsis, Eye, EyeOff, Inbox, ListFilter, Pause, Play, Plus, Repeat2, Settings2, SlidersHorizontal, Trash2 } from '@lucide/vue'
import { account, api, usePageRead } from '../../app/session'
import { dateLabel, firstTodayGoalTask, isAborted, newRule, orderBy, shiftDay, useAction, wallTime, weekStart, type FocusState, type Goal, type Rule, type Task, type TimerStatus, type TimeWindow } from '../../shared/planner'
import TaskSettings from './TaskSettings.vue'
import EditorDialog from '../../shared/ui/EditorDialog.vue'
import EmptyState from '../../shared/ui/EmptyState.vue'
import Timeline from '../time/Timeline.vue'
import PeriodNav from '../time/PeriodNav.vue'
import { useTaskDrag } from './taskDrag'
import TaskTitleInput from './TaskTitleInput.vue'
import CreatedStamp from '../../shared/ui/CreatedStamp.vue'
import RecurrenceFields from './RecurrenceFields.vue'
import { recordTaskTitle } from './taskSuggestions'
import { editingSession } from '../../app/editingSession'
import { usePeriodData, usePeriodRoute } from '../time/periodView'
import ActionFeedback from '../../shared/ui/ActionFeedback.vue'
import CaptureStatus from '../capture/CaptureStatus.vue'
import { captureDelivery } from '../capture/captureQueue'
import PlannerInsights from './PlannerInsights.vue'
import WeekDayActivity, { type PlanningEvent } from './WeekDayActivity.vue'

type Plan = { today: string; day: string; week: string; tasks: Task[] }
type InboxData = { today: string; tasks: Task[]; upcoming: Task[] }
const route = useRoute()
const router = useRouter()
const inbox = route.name === 'inbox'
const todayView = route.name === 'home'
const { active, day: selectedDay, period, selectDay, select } = usePeriodRoute()
const read = usePageRead()
const plan = ref<Plan>()
const inboxData = ref<InboxData>()
const taskStatus = ref('')
const archivedTask = ref<Task>()
const scheduling = ref<Task>()
const inboxDays = computed(() => {
  const data = inboxData.value
  if (!data) return []
  const byDay = new Map<string, Task[]>()
  for (const task of data.upcoming ?? []) {
    if (!task.day) continue
    const tasks = byDay.get(task.day) ?? []
    tasks.push(task)
    byDay.set(task.day, tasks)
  }
  return Array.from({ length: 7 }, (_, index) => {
    const day = shiftDay(data.today, index)
    return { day, tasks: byDay.get(day) ?? [] }
  })
})
const today = computed(() => plan.value?.today ?? inboxData.value?.today)
const ready = computed(() => inbox ? !!inboxData.value : !!plan.value)
const goals = ref<Goal[]>([])
const goalsReady = ref(false)
const goalsError = ref('')
const goalsWeek = computed(() => !inbox && !todayView && selectedDay.value ? weekStart(selectedDay.value) : '')
const goalsLoadedWeek = ref<string>()
const insightGoals = computed(() => !inbox && goalsReady.value && goalsLoadedWeek.value === goalsWeek.value ? goals.value : undefined)
const goalByID = computed(() => new Map(goals.value.map(goal => [goal.id, goal])))
const recentKey = 'mission-recent-goals:' + account.value?.username
const recentIds = ref<number[]>([])
try {
  const stored: unknown = JSON.parse(localStorage.getItem(recentKey) ?? '[]')
  if (Array.isArray(stored)) recentIds.value = stored.filter(Number.isSafeInteger).slice(0, 3)
} catch { /* Recent goals can be inferred from task history. */ }
const recentGoals = computed(() => {
  const eligible = goals.value.filter(goal => !goal.archived && !goal.shared)
  const history = eligible.filter(goal => goal.lastTaskAt)
    .sort((a, b) => Date.parse(b.lastTaskAt!) - Date.parse(a.lastTaskAt!))
  return [...new Set([...recentIds.value, ...history.map(goal => goal.id)])]
    .flatMap(id => eligible.find(goal => goal.id === id) ?? []).slice(0, 3)
})

function rememberGoal(id: number | null) {
  if (id == null || goalByID.value.get(id)?.shared) return
  recentIds.value = [id, ...recentIds.value.filter(previous => previous !== id)].slice(0, 3)
  try { localStorage.setItem(recentKey, JSON.stringify(recentIds.value)) } catch { /* Keep the current session usable. */ }
}
const filter = ref<number | '' | 'unassigned'>('')
const viewOptions = ref(false)
const sort = ref<'plan' | 'new' | 'old' | 'title'>('plan')
const sortOptions = [
  { value: 'plan', label: 'Planreihenfolge' },
  { value: 'new', label: 'Zuletzt erstellt' },
  { value: 'old', label: 'Zuerst erstellt' },
  { value: 'title', label: 'Nach Titel' },
] as const
const goalFilters = computed(() => [
  { value: '' as const, label: 'Alle Ziele' },
  { value: 'unassigned' as const, label: 'Ohne Ziel' },
  ...goals.value.map(goal => ({ value: goal.id, label: goal.title, color: goal.color, literal: true })),
])
const weekView = computed(() => !inbox && !todayView && period.value === 'week')
const weekEvents = ref<{ week: string; events: PlanningEvent[] | null }>()
const eventsByDay = computed(() => {
  const grouped = new Map<string, PlanningEvent[]>()
  if (!weekEvents.value || weekEvents.value.week !== plan.value?.week) return grouped
  for (const event of weekEvents.value.events ?? []) {
    const items = grouped.get(event.day)
    if (items) items.push(event)
    else grouped.set(event.day, [event])
  }
  return grouped
})
const board = ref<HTMLElement>()
const mobilePane = ref<'tasks' | 'schedule'>('tasks')
const todayTimeline = ref<InstanceType<typeof Timeline>>()
const showDone = ref(true)
const quickTitles = editingSession().titles
const timer = ref<TimerStatus>()
const timerError = ref('')
const activity = ref<TimeWindow>()
const activityError = ref('')
const zone = computed(() => account.value?.timezone ?? 'Europe/Berlin')
const activeTask = computed(() => timer.value?.taskId)
const liveClock = ref(Date.now())
const liveDuration = computed(() => timer.value?.startedAt
  ? Math.max(0, Math.floor((liveClock.value - Date.parse(timer.value.startedAt)) / 1000)) : 0)
const weekTarget = computed(() => goals.value.reduce((sum, goal) => goal.archived ? sum : sum + goal.targetMinutes * 60, 0))
const todayEntries = computed(() => activity.value?.entries ?? [])
const todayInsight = computed(() => {
  const window = activity.value
  const day = window?.days[0]
  if (!window || !day) return
  const running = window.running
  return {
    goal: day.goalSeconds + (running?.goalTitle ? running.seconds : 0),
    other: day.otherSeconds + (running && !running.goalTitle ? running.seconds : 0),
    week: window.weekGoalSeconds ?? null,
    target: weekTarget.value,
  }
})
const tracked = computed(() => {
  const totals = new Map<number, number>()
  for (const entry of todayEntries.value) totals.set(entry.taskId, (totals.get(entry.taskId) ?? 0) + entry.seconds)
  return totals
})
const draft = ref<Task>()
const goalOptions = computed(() => {
  const current = draft.value?.goalId
  return [
    { value: null, label: 'Ohne Ziel' },
    ...(!goalsReady.value && current ? [{ value: current, label: 'Aktuelles Ziel' }] : []),
    ...goals.value.filter(goal => (!goal.archived && !goal.shared) || goal.id === current)
      .map(goal => ({ value: goal.id, label: goal.title, color: goal.color, literal: true })),
  ]
})
const openMenu = ref<number>()
const confirmOnOpen = ref(false)
const rule = ref<Rule>(newRule())
const ruleReady = ref(false)
const ruleError = ref('')
const future = ref(false)
const { busy, error, run } = useAction()
const columns = computed(() => inbox ? [null] : !plan.value ? []
  : weekView.value ? Array.from({ length: 7 }, (_, i) => shiftDay(plan.value!.week, i)) : [plan.value.day])
const tasks = computed(() => (inbox ? inboxData.value?.tasks : plan.value?.tasks) ?? [])
function carried(task: Task) {
  return !!(todayView && task.day && today.value && task.day < today.value &&
    (task.completedAt ? wallTime(task.completedAt, zone.value).slice(0, 10) === today.value : !task.seriesId))
}
const prioritized = computed(() => {
  const order = sort.value
  return [...tasks.value].sort((a, b) => {
    const aCarried = carried(a)
    const bCarried = carried(b)
    if (aCarried !== bCarried) return Number(aCarried) - Number(bCarried)
    if (order !== 'plan') return orderBy(order, a, b)
    return aCarried ? b.day!.localeCompare(a.day!) : 0
  })
})
const grouped = computed(() => {
  const days = new Map<string | null, { open: Task[]; done: Task[] }>()
  for (const task of prioritized.value) {
    if (filter.value !== '' && task.goalId !== (filter.value === 'unassigned' ? null : filter.value)) continue
    const day = carried(task) ? today.value! : task.day
    let group = days.get(day)
    if (!group) {
      group = { open: [], done: [] }
      days.set(day, group)
    }
    group[task.completedAt ? 'done' : 'open'].push(task)
  }
  return days
})
let timerRequest = 0
let activityRequest = 0
let goalsRequest = 0
let ruleRequest = 0

const { load, readError, switching } = usePeriodData<Plan | InboxData>(
  () => !active.value ? '' : inbox ? '/inbox' : todayView ? '/plan?day=&carry=1' : '/plan?day=' + selectedDay.value,
  data => {
    if (!data) { plan.value = undefined; inboxData.value = undefined }
    else if ('week' in data) plan.value = data
    else inboxData.value = data
  },
)
const { load: loadWeekActivity, readError: weekActivityError } = usePeriodData<{ week: string; events: PlanningEvent[] | null }>(
  () => active.value && weekView.value && plan.value ? '/plan/activity?day=' + plan.value.week : '',
  data => { weekEvents.value = data },
)

async function loadGoals() {
  if (!active.value) return
  const request = ++goalsRequest
  const week = goalsWeek.value
  goalsError.value = ''
  try {
    const data = await read<Goal[]>(inbox ? '/goals' : '/goals?progress=1&day=' + week)
    if (request !== goalsRequest) return
    goals.value = data ?? []
    goalsLoadedWeek.value = week
    goalsReady.value = true
  } catch (cause) {
    if (request === goalsRequest && !isAborted(cause)) goalsError.value = 'Ziele konnten nicht geladen werden.'
  }
}

async function loadTimer() {
  const request = ++timerRequest
  try {
    const state = await read<TimerStatus>('/focus/status')
    if (request !== timerRequest) return
    timer.value = state
    timerError.value = ''
  } catch (cause) {
    if (request === timerRequest && !isAborted(cause)) timerError.value = 'Der Timerstatus konnte nicht geladen werden.'
  }
}

async function loadActivity() {
  if (!todayView) return
  const request = ++activityRequest
  try {
    const data = await read<TimeWindow>('/log?period=day&summary=week')
    if (request !== activityRequest) return
    activity.value = data
    activityError.value = ''
  } catch (cause) {
    if (request === activityRequest && !isAborted(cause)) activityError.value = 'Die Zeitachse konnte nicht geladen werden.'
  }
}

function reload() {
  error.value = ''
  void load()
  if (weekView.value) void loadWeekActivity()
  loadExtras()
}

watch(captureDelivery, entry => {
  if (inbox && entry?.kind === 'task') void load()
  if (weekView.value && entry?.kind === 'idea') void loadWeekActivity()
})
watch(goalsWeek, loadGoals)
watch(() => timer.value?.entryId, (entry, previous) => { if (!inbox && previous && entry !== previous) void loadGoals() })

async function showSchedule() {
  if (mobilePane.value === 'schedule') return
  mobilePane.value = 'schedule'
  await nextTick()
  todayTimeline.value?.jumpToNow()
}

function loadExtras() {
  void loadGoals()
  if (!inbox) void loadTimer()
  void loadActivity()
}

function visible(day: string | null, complete: boolean, unassigned?: boolean) {
  const rows = grouped.value.get(day)?.[complete ? 'done' : 'open'] ?? []
  return unassigned === undefined ? rows : rows.filter(task => (task.goalId == null) === unassigned)
}

function closeViewOptions() {
  viewOptions.value = false
  document.getElementById('task-view-trigger')?.focus({ preventScroll: true })
}

if (todayView) {
  watch(() => today.value && visible(today.value, false, false)[0]?.id, id => {
    firstTodayGoalTask.value = id || undefined
  }, { immediate: true, flush: 'sync' })
  onUnmounted(() => { firstTodayGoalTask.value = undefined })
}

function edit(task?: Task, confirm = false) {
  error.value = ''
  const day = inbox ? null : selectedDay.value && !todayView ? selectedDay.value : today.value ?? null
  confirmOnOpen.value = confirm
  const goal = goalByID.value.get(Number(filter.value))
  draft.value = task ? { ...task } : { id: 0, title: '', notes: '', goalId: goal && !goal.shared && !goal.archived ? goal.id : null, day, completedAt: null }
  rule.value = newRule()
  future.value = false
  ruleReady.value = false
  ruleError.value = ''
  ++ruleRequest
  if (task?.seriesId && !confirm) void loadRule()
}

async function loadRule() {
  const task = draft.value
  if (!task?.seriesId) return
  const request = ++ruleRequest
  ruleError.value = ''
  try {
    const loaded = await read<Rule>('/series?id=' + task.seriesId)
    if (request !== ruleRequest || draft.value?.id !== task.id) return
    rule.value = loaded
    ruleReady.value = true
  } catch (cause) {
    if (request === ruleRequest && !isAborted(cause)) ruleError.value = 'Die Serie konnte nicht geladen werden.'
  }
}

function quickAdd(day: string | null, event: SubmitEvent) {
  const key = day ?? 'inbox'
  const original = quickTitles.value[key]
  const title = original?.trim()
  if (!title) return
  const goal = goals.value.find(item => item.id === filter.value && !item.shared && !item.archived)
  void run(async () => {
    const placement = (event.submitter as HTMLButtonElement | null)?.value === 'top' ? 'top' : 'bottom'
    await api('/tasks', { title, day, goalId: goal?.id ?? null, placement })
    rememberGoal(goal?.id ?? null)
    recordTaskTitle(title)
    if (quickTitles.value[key] === original) delete quickTitles.value[key]
    if (!goal && filter.value !== 'unassigned') filter.value = ''
    await load()
  })
}

function track(task: Task) {
  const source = route.name
  void run(async () => {
    ++timerRequest
    const running = activeTask.value === task.id ? timer.value?.entryId : null
    const state = running
      ? await api<FocusState>('/focus/pause', { entryId: running })
      : await api<FocusState>('/focus/start', { taskId: task.id })
    timer.value = { entryId: state.entryId, taskId: state.entryId ? state.task?.id ?? null : null, startedAt: state.startedAt }
    liveClock.value = Date.now()
    timerError.value = ''
    if (!running && route.name === source) await router.push({ name: 'focus' })
    if (route.name === source) void loadActivity()
  })
}

function save() {
  const task = draft.value
  if (!task) return
  void run(async () => {
    if ((task.seriesId && future.value) || (!task.seriesId && rule.value.frequency !== 'none')) {
      await api('/series', { task: { ...task, day: task.seriesDay || task.day || null }, rule: { ...rule.value, end: rule.value.end || null } })
    } else {
      await api('/tasks', { ...task, day: task.day || null })
    }
    if (!task.id) {
      recordTaskTitle(task.title)
      mobilePane.value = 'tasks'
    }
    rememberGoal(task.goalId)
    draft.value = undefined
    await load()
  })
}

function visibleCards(column: Element) {
  return Array.from(column.querySelectorAll<HTMLElement>('[data-task-id]'))
    .filter(card => !card.closest('details:not([open])') && card.getClientRects().length)
}

function focusAfterTaskChange(task: Task, preferMoved = false) {
  const root = board.value
  const row = root?.querySelector<HTMLElement>(`[data-task-id="${task.id}"]`)
  const column = row?.closest<HTMLElement>('.day-column')
  const origin = document.activeElement
  const inDialog = origin?.closest('dialog') && (scheduling.value?.id === task.id || draft.value?.id === task.id)
  if (!root || !row || !column || (!row.contains(origin) && !inDialog)) return
  const peers = visibleCards(column).filter(card => card.classList.contains('done') === !!task.completedAt)
  const index = peers.indexOf(row)
  const neighbors = [...peers.slice(index + 1), ...peers.slice(0, index).reverse()].map(card => card.dataset.taskId)
  const ids = preferMoved ? [String(task.id), ...neighbors] : neighbors
  return async () => {
    await nextTick()
    const focused = document.activeElement
    if (!root.isConnected || (focused !== document.body && focused !== origin && !row.contains(focused))) return
    for (const id of ids) {
      const title = root.querySelector<HTMLElement>(`[data-task-id="${id}"] .task-title`)
      if (title && !title.closest('details:not([open])') && title.getClientRects().length) {
        title.focus()
        return
      }
    }
    column.querySelector<HTMLInputElement>('.planner-capture input')?.focus()
  }
}

function move(task: Task, day: string | null, before: number | null = null) {
  if (before === task.id) return
  const restoreFocus = focusAfterTaskChange(task, true)
  void run(async () => {
    const oldPlan = plan.value
    const oldInbox = inboxData.value
    const ordered = tasks.value.filter(item => item.id !== task.id)
    const inView = inbox ? day === null : !!(day && oldPlan && day >= oldPlan.week && day < shiftDay(oldPlan.week, 7))
    if (inView) {
      const next = before === null ? -1 : ordered.findIndex(item => item.id === before)
      if (next < 0) ordered.push({ ...task, day })
      else ordered.splice(next, 0, { ...task, day })
    }
    if (oldPlan) plan.value = { ...oldPlan, tasks: ordered }
    if (oldInbox) {
      const upcoming = [...(oldInbox.upcoming ?? [])]
      if (day && day >= oldInbox.today && day < shiftDay(oldInbox.today, 7)) upcoming.push({ ...task, day })
      inboxData.value = { ...oldInbox, tasks: ordered, upcoming }
    }
    try {
      await api('/tasks/move', { id: task.id, day, before })
    } catch (cause) {
      if (plan.value?.day === oldPlan?.day) plan.value = oldPlan
      if (oldInbox) inboxData.value = oldInbox
      await restoreFocus?.()
      throw cause
    }
    if (inbox && day) {
      archivedTask.value = undefined
      taskStatus.value = t('Eingeplant: ') + task.title + ' · ' + dateLabel(day, { weekday: 'long', day: 'numeric', month: 'long' })
      if (scheduling.value?.id === task.id) {
        scheduling.value = undefined
      }
    }
    await load()
    await restoreFocus?.()
  })
}

const { drag, start: dragStart, over: dragOver, leave: dragLeave, end: dragEnd, drop, previewFor, rows: dragRows } =
  useTaskDrag(visible, move, (task, day) => task.day === day)

function nudge(task: Task, direction: -1 | 1) {
  if (sort.value !== 'plan') return
  const list = visible(task.day, Boolean(task.completedAt), task.goalId == null).filter(item => item.day === task.day)
  const index = list.findIndex(item => item.id === task.id)
  const before = list[index + (direction === 1 ? 2 : -1)]?.id ?? null
  if (index + direction >= 0 && index + direction < list.length) move(task, task.day, before)
}

function closeTaskMenu(event: Event) {
  openMenu.value = undefined
  const row = (event.currentTarget as HTMLElement).closest('li')
  row?.querySelector<HTMLElement>('.task-order')?.focus()
}

function moveFromMenu(event: MouseEvent, task: Task, direction: -1 | 1) {
  closeTaskMenu(event)
  nudge(task, direction)
}

function openFromMenu(event: MouseEvent, task: Task, confirm = false) {
  closeTaskMenu(event)
  edit(task, confirm)
}

function archiveFromMenu(event: MouseEvent, task: Task) {
  closeTaskMenu(event)
  const restoreFocus = focusAfterTaskChange(task)
  void run(async () => {
    await api('/tasks/archive', { id: task.id, archived: true })
    archivedTask.value = task
    taskStatus.value = t('Archiviert') + ' · ' + task.title
    await load()
    await restoreFocus?.()
    if (!inbox) void loadTimer()
    void loadActivity()
  })
}

function undoArchive() {
  const task = archivedTask.value
  if (!task) return
  const origin = document.activeElement
  void run(async () => {
    await api('/tasks/archive', { id: task.id, archived: false })
    archivedTask.value = undefined
    taskStatus.value = t('Wiederhergestellt') + ' · ' + task.title
    await load()
    await nextTick()
    if (document.activeElement === origin || document.activeElement === document.body) {
      const title = board.value?.querySelector<HTMLElement>(`[data-task-id="${task.id}"] .task-title`)
      const input = board.value?.querySelector<HTMLInputElement>('.planner-capture input')
      const target = title && !title.closest('details:not([open])') ? title : input
      target?.focus()
    }
  })
}

function canTrack(task: Task) {
  return !task.completedAt && (activeTask.value === task.id || !activeTask.value && (task.day === today.value || carried(task)))
}

function stopwatch(value: number) {
  const minutes = Math.floor(value / 60)
  return (minutes >= 60 ? Math.floor(minutes / 60) + ':' + String(minutes % 60).padStart(2, '0') : String(minutes)) +
    ':' + String(value % 60).padStart(2, '0')
}

function taskKey(event: KeyboardEvent, task: Task) {
  if (event.ctrlKey || event.metaKey || event.isComposing || busy.value) return
  if (event.key === 'Delete' && !event.altKey) {
    event.preventDefault()
    edit(task, true)
    return
  }
  if (!event.altKey && event.key.toLowerCase() === 'x') {
    event.preventDefault()
    complete(task)
    return
  }
  if (!event.altKey && event.key.toLowerCase() === 't' && timer.value && !timerError.value && canTrack(task)) {
    event.preventDefault()
    track(task)
    return
  }
  const vertical = event.key === 'ArrowUp' || event.key === 'ArrowDown'
  if (!vertical && event.key !== 'ArrowLeft' && event.key !== 'ArrowRight') return
  const direction = event.key === 'ArrowUp' || event.key === 'ArrowLeft' ? -1 : 1
  event.preventDefault()
  if (event.altKey) {
    if (vertical) nudge(task, direction)
    else if (!inbox && task.day) move(task, shiftDay(carried(task) ? today.value! : task.day, direction))
    return
  }
  const row = (event.currentTarget as HTMLElement).closest('[data-task-id]')
  const column = row?.closest('.day-column')
  if (!row || !column) return
  const rows = visibleCards(column)
  const index = rows.findIndex(item => item === row)
  const nextColumn = direction > 0 ? column.nextElementSibling : column.previousElementSibling
  const next = vertical ? rows[index + direction] : nextColumn && visibleCards(nextColumn)[0]
  const target = next?.querySelector<HTMLElement>('.task-title') ?? (!vertical && nextColumn ? nextColumn.querySelector<HTMLInputElement>('.planner-capture input') : null)
  target?.focus()
}

function deleteTask() {
  const task = draft.value
  if (!task?.id) return
  const restoreFocus = focusAfterTaskChange(task)
  void run(async () => {
    await api('/tasks/delete', { id: task.id })
    draft.value = undefined
    if (!inbox) {
      if (activeTask.value === task.id) timer.value = { taskId: null, entryId: null }
      void loadTimer()
      void loadActivity()
    }
    await load()
    await restoreFocus?.()
  })
}

function complete(task: Task) {
  const restoreFocus = focusAfterTaskChange(task, !!task.completedAt)
  void run(async () => {
    await api('/tasks/complete', { id: task.id, complete: !task.completedAt })
    if (!inbox) {
      if (activeTask.value === task.id) timer.value = { taskId: null, entryId: null }
      void loadTimer()
      void loadActivity()
    }
    await load()
    await restoreFocus?.()
  })
}

let refresh: ReturnType<typeof setInterval>
let ticker: ReturnType<typeof setInterval>
onMounted(() => {
  loadExtras()
  refresh = setInterval(() => {
    if (!busy.value && !inbox && !document.hidden) {
      void loadTimer()
      if (activeTask.value || activity.value?.running) void loadActivity()
    }
  }, 20000)
  ticker = setInterval(() => { if (activeTask.value) liveClock.value = Date.now() }, 1000)
})
onUnmounted(() => { clearInterval(refresh); clearInterval(ticker) })
watch([weekView, () => plan.value?.week], async () => {
  if (!weekView.value || !today.value) return
  await nextTick()
  const column = board.value?.querySelector('.day-column.is-today')
  if (column && board.value) board.value.scrollLeft += column.getBoundingClientRect().left - board.value.getBoundingClientRect().left
    - (board.value.clientWidth - column.clientWidth) / 2
  else if (board.value) board.value.scrollLeft = 0
})
watch([() => route.query.neu, ready, switching], () => {
  if (active.value && route.query.neu === '1' && ready.value && !switching.value) {
    edit()
    const query = { ...route.query }
    delete query.neu
    void router.replace({ path: route.path, query })
  }
})
watch([() => route.query.aufgabe, tasks, switching], ([id, cards, changing]) => {
  if (!active.value || changing || typeof id !== 'string' || !/^\d+$/.test(id)) return
  const task = cards.find(item => item.id === Number(id))
  if (!task) return
  edit(task)
  void router.replace({ path: route.path, query: { ...route.query, aufgabe: undefined } })
}, { immediate: true })
</script>

<template>
  <div class="page-heading product-heading planner-heading" :class="{ 'today-heading': todayView }">
    <div>
      <ModuleHeading>{{ inbox ? 'Inbox' : todayView && plan ? dateLabel(plan.day, { weekday: 'long', day: 'numeric', month: 'long' }) : todayView ? t('Heute') : t('Wochenplan') }}</ModuleHeading>
    </div>
    <div class="actions planner-heading-actions">
      <PlannerInsights :goals="insightGoals" :time="todayView ? todayInsight : undefined" />
      <button v-if="!todayView" class="primary action-button" :disabled="!ready || busy || switching" @click="edit()"><Plus :size="17" /> {{ t('Neue Aufgabe') }}</button>
    </div>
  </div>
  <p v-if="(error || readError) && !draft && !scheduling" class="notice" role="alert">{{ t(error || readError) }} <button class="secondary" @click="reload">{{ t('Neu laden') }}</button></p>
  <p v-if="goalsError" class="muted hint" role="status">{{ t(goalsError) }} <button class="secondary compact" @click="loadGoals">{{ t('Erneut laden') }}</button></p>
  <p v-if="weekView && weekActivityError" class="muted hint" role="status">{{ t(weekActivityError) }} <button class="secondary compact" @click="loadWeekActivity">{{ t('Erneut laden') }}</button></p>
  <p v-if="timerError" class="muted hint" role="status">{{ t(timerError) }} <button class="secondary compact" @click="loadTimer">{{ t('Erneut laden') }}</button></p>
  <TaskSettings v-if="draft" :key="draft.id" v-model:title="draft.title" v-model:notes="draft.notes" :created-at="draft.createdAt"
                :existing="!!draft.id" :completed="!!draft.completedAt" :recurring="!!draft.seriesId"
                :deletable="!!draft.id" :confirm-on-open="confirmOnOpen" :busy="busy" :error="error"
                @close="draft = undefined; error = ''" @save="save" @delete="deleteTask">
    <div class="form-row task-planning-fields">
      <div class="field">
      <span>{{ t('Ziel') }}</span>
      <OptionMenu v-model="draft.goalId" :label="t('Ziel')" :options="goalOptions"
                  :disabled="!goalsReady || !!goalByID.get(draft.goalId ?? 0)?.shared" />
      <div v-if="goalsReady && recentGoals.length && !goalByID.get(draft.goalId ?? 0)?.shared" class="recent-goals">
        <small>{{ t('Zuletzt verwendet') }}</small>
        <div class="actions">
          <button v-for="goal in recentGoals" :key="goal.id" type="button" :class="'goal-' + goal.color"
                  :title="goal.title" :aria-pressed="draft.goalId === goal.id" @click="draft.goalId = goal.id">
            <span aria-hidden="true"></span><span>{{ goal.title }}</span>
          </button>
        </div>
      </div>
      </div>
      <div class="field">
        <label class="field">{{ t('Geplant für') }}<input v-model="draft.day" type="date" :required="!draft.seriesId && rule.frequency !== 'none'" :disabled="!!draft.seriesId && future"></label>
        <div class="actions date-shortcuts" v-if="!(draft.seriesId && future)">
          <button v-if="today" type="button" class="icon-button" @click="draft.day = today">{{ t('Heute') }}</button>
          <button type="button" class="icon-button" :disabled="!draft.day" @click="draft.day = null">{{ t('In die Inbox') }}</button>
        </div>
      </div>
    </div>
    <details v-if="!draft.goalId || (goalsReady && !goalByID.get(draft.goalId)?.shared)" class="settings-repeat" :open="!!draft.seriesId">
      <summary><Repeat2 :size="16" /> {{ t('Wiederholung') }} <ChevronRight :size="15" class="settings-chevron" /></summary>
      <div class="settings-repeat-fields">
      <label v-if="draft.seriesId" class="inline-field"><input v-model="future" type="checkbox" :disabled="!ruleReady"> {{ t('Ab dem') }} {{ dateLabel(draft.seriesDay!) }} {{ t('ändern') }}</label>
      <p v-if="ruleError" class="muted hint" role="status">{{ t(ruleError) }} <button type="button" class="secondary compact" @click="loadRule">{{ t('Erneut laden') }}</button></p>
      <RecurrenceFields v-if="!draft.seriesId || future" v-model="rule" :start="draft.seriesDay || draft.day" :existing="!!draft.seriesId" />
      </div>
    </details>
  </TaskSettings>
  <EditorDialog v-if="scheduling" class="schedule-dialog" :title="t('Tag auswählen')" :busy="busy" :error="error" @close="scheduling = undefined; error = ''">
    <p class="schedule-task-title">{{ scheduling.title }}</p>
    <div class="schedule-options">
      <button v-for="item in inboxDays" :key="item.day" type="button" :disabled="busy" :autofocus="item.day === today" @click="move(scheduling, item.day)">
        <span>{{ item.day === today ? t('Heute') : dateLabel(item.day, { weekday: 'long' }) }}</span>
        <time :datetime="item.day">{{ dateLabel(item.day) }}</time><ArrowRight :size="15" />
      </button>
    </div>
  </EditorDialog>
  <ActionFeedback :message="taskStatus" :undoable="!!archivedTask" :busy="busy" @undo="undoArchive" />
  <CaptureStatus v-if="inbox" quiet />
  <div v-if="plan && !todayView" class="plan-toolbar planner-toolbar">
    <PeriodNav :day="selectedDay || plan.today" :loading="switching"
               :step="weekView ? 7 : 1" :current-label="t('Heute')" :busy="busy" @change="selectDay" />
    <div class="actions planner-toolbar-tools">
      <div class="segmented" :aria-label="t('Zeitraum')">
        <button :aria-pressed="!weekView" @click="select({ ansicht: 'tag' })">{{ t('Tag') }}</button>
        <button :aria-pressed="weekView" @click="select({ ansicht: 'woche' })">{{ t('Woche') }}</button>
      </div>
      <OptionMenu v-model="filter" :label="t('Nach Ziel filtern')" :options="goalFilters" :icon="ListFilter" :disabled="!goalsReady" />
      <button class="icon-button secondary planner-completed-toggle" type="button" :title="showDone ? t('Erledigte ausblenden') : t('Erledigte anzeigen')"
              :aria-label="t('Erledigte anzeigen')" :aria-pressed="showDone" @click="showDone = !showDone"><Eye v-if="showDone" :size="16" /><EyeOff v-else :size="16" /></button>
    </div>
  </div>
  <div v-if="ready && (todayView || inbox)" class="mobile-planner-panes segmented" role="group" :aria-label="t('Ansicht')">
    <button type="button" aria-controls="planner-board" :aria-pressed="mobilePane === 'tasks'" @click="mobilePane = 'tasks'">
      {{ t('Aufgaben') }}<span v-if="visible(inbox ? null : today ?? null, false).length" class="list-count" aria-hidden="true">{{ visible(inbox ? null : today ?? null, false).length }}</span>
    </button>
    <button type="button" aria-controls="planner-side" :aria-pressed="mobilePane === 'schedule'" @click="showSchedule">
      <CalendarDays :size="15" aria-hidden="true" />{{ inbox ? t('Nächste sieben Tage') : t('Zeitachse') }}
    </button>
  </div>
  <div v-if="ready" :class="{ 'today-layout': todayView, 'inbox-layout': inbox }" :data-mobile-pane="todayView || inbox ? mobilePane : undefined">
  <div id="planner-board" ref="board" :inert="switching" :aria-busy="switching" :class="['planner-grid', { 'week-grid': weekView, 'today-board': todayView, 'is-dragging': !!drag }]">
    <section v-for="day in columns" :key="day ?? 'inbox'" :class="['panel day-column', { 'is-today': day === today, 'past-column': day && today && day < today, 'is-drop-target': previewFor(day, false) || previewFor(day, true) }]"
             @dragenter="dragOver($event, day)" @dragover="dragOver($event, day)" @dragleave="dragLeave($event, day)" @drop="drop($event, day)">
      <div class="day-heading">
        <h2 v-if="todayView || inbox">{{ t('Aufgaben') }} <span class="list-count" :title="t('Offene Aufgaben')">{{ visible(day, false).length }}</span></h2>
        <h2 v-else-if="day">{{ dateLabel(day, { weekday: weekView ? 'short' : 'long' }) }} <span class="day-number">{{ dateLabel(day, { day: 'numeric' }) }}</span></h2>
        <div v-if="todayView || inbox" class="actions today-board-actions">
          <button id="task-view-trigger" type="button" class="secondary action-button view-trigger" :class="{ 'view-custom': filter || sort !== 'plan' }"
                  :aria-expanded="viewOptions" :aria-controls="viewOptions ? 'task-view-options' : undefined" @click="viewOptions = !viewOptions">
            <SlidersHorizontal :size="15" />{{ t('Ansicht') }}<i v-if="filter || sort !== 'plan'" :aria-label="t('Ansicht angepasst')"></i>
          </button>
          <button v-if="todayView" class="icon-button secondary" :disabled="busy" @click="edit()" :aria-label="t('Neue Aufgabe')" :title="t('Neue Aufgabe') + ' (N)'"><Plus :size="17" /></button>
        </div>
      </div>
      <section v-if="viewOptions && (todayView || inbox)" id="task-view-options" class="task-view-options" :aria-label="t('Ansicht')" @keydown.esc="closeViewOptions">
        <div class="field"><span>{{ t('Sortierung') }}</span>
          <OptionMenu v-model="sort" :label="t('Aufgaben sortieren')" :options="sortOptions" />
        </div>
        <div class="field"><span>{{ t('Ziel') }}</span>
          <OptionMenu v-model="filter" :label="t('Nach Ziel filtern')" :options="goalFilters" :disabled="!goalsReady" />
        </div>
        <label v-if="todayView" class="inline-field task-view-completed"><input v-model="showDone" type="checkbox">{{ t('Erledigte anzeigen') }}</label>
        <button v-if="filter || sort !== 'plan'" type="button" class="text-button view-reset" @click="sort = 'plan'; filter = ''">{{ t('Filter zurücksetzen') }}</button>
      </section>
      <form class="quick-add planner-capture" @submit.prevent="quickAdd(day, $event)">
        <Plus :size="16" aria-hidden="true" />
        <TaskTitleInput v-model="quickTitles[day ?? 'inbox']" :placeholder="weekView ? t('Erfassen') : t('Aufgabe erfassen')" :aria-label="[t('Aufgabe erfassen'), day && dateLabel(day)].filter(Boolean).join(' · ')" />
        <div class="capture-placement">
          <button class="icon-button" :disabled="busy || !quickTitles[day ?? 'inbox']?.trim()" type="submit" value="bottom" :aria-label="t('Unten hinzufügen')" :title="t('Unten hinzufügen')"><ArrowDown v-if="!inbox" :size="14" /><ArrowRight v-else :size="15" /><span v-if="todayView">{{ t('Unten') }}</span></button>
          <button v-if="!inbox" class="icon-button" :disabled="busy || !quickTitles[day ?? 'inbox']?.trim()" type="submit" value="top" :aria-label="t('Oben hinzufügen')" :title="t('Oben hinzufügen')"><ArrowUp :size="14" /><span v-if="todayView">{{ t('Oben') }}</span></button>
        </div>
      </form>
      <template v-if="!visible(day, false).length && !(showDone && visible(day, true).length) && !previewFor(day, false) && !previewFor(day, true)">
        <p v-if="weekView" class="muted empty-tasks">{{ filter ? t('Keine passenden Aufgaben.') : t('Keine offenen Aufgaben.') }}</p>
        <EmptyState v-else :icon="filter ? ListFilter : inbox ? Inbox : CheckCheck"
                    :title="filter ? t('Keine passenden Aufgaben.') : inbox ? t('Die Inbox ist leer.') : t('Keine offenen Aufgaben.')">
          <button v-if="filter && !viewOptions" type="button" class="secondary compact" @click="filter = ''">{{ t('Filter zurücksetzen') }}</button>
        </EmptyState>
      </template>
      <template v-for="unassigned in [false, true]" :key="String(unassigned)">
      <component :is="unassigned ? 'details' : 'div'" class="plan-lane" :class="{ 'unassigned-lane': unassigned }" :open="unassigned ? true : undefined"
                 v-if="visible(day, false, unassigned).length || showDone && visible(day, true, unassigned).length || previewFor(day, false, unassigned) || previewFor(day, true, unassigned)">
      <summary v-if="unassigned" class="done-label"><ChevronRight :size="14" aria-hidden="true" /> {{ t('Ohne Ziel') }} <span>{{ visible(day, false, true).length + (showDone ? visible(day, true, true).length : 0) }}</span></summary>
      <template v-for="done in (showDone ? [false, true] : [false])" :key="String(done)">
        <component :is="done ? 'details' : 'div'" v-if="visible(day, done, unassigned).length || previewFor(day, done, unassigned)"
                   :class="{ 'done-group': done }" :open="done ? true : undefined">
          <summary v-if="done" class="done-label"><ChevronRight :size="14" aria-hidden="true" /> {{ t('Erledigt') }} <span>{{ visible(day, true, unassigned).length }}</span></summary>
          <TransitionGroup name="plan-slot" tag="ul" class="task-list" :css="!!drag" :data-task-group="done ? 'done' : 'open'" :data-unassigned="String(unassigned)">
          <template v-for="(task, index) in dragRows(day, done, unassigned)" :key="task?.id ?? 'preview'">
          <li v-if="task" :key="task.id" :data-task-id="task.id" :data-carry="carried(task) ? '' : undefined"
              :class="['task-card', 'creation-row', 'goal-' + (goalByID.get(task.goalId ?? 0)?.color ?? 'neutral'), { done, 'task-live': activeTask === task.id, 'drag-origin': drag?.task.id === task.id }]" :draggable="!busy && !carried(task) && sort === 'plan'"
              @dragstart="dragStart($event, task)" @dragend="dragEnd" @keydown.esc="openMenu === task.id && closeTaskMenu($event)">
            <button class="icon-button task-status" :aria-label="done ? t('Wieder öffnen') : t('Erledigen')" :disabled="busy" @click="complete(task)">
              <Check v-if="done" :size="16" /><Circle v-else :size="17" />
            </button>
            <div class="task-heading creation-heading">
              <CreatedStamp :value="task.createdAt" />
              <button class="task-title" :title="task.title" @click="edit(task)" @keydown="taskKey($event, task)">
                <span class="task-name">{{ task.title }}</span>
              </button>
            </div>
            <div class="task-meta">
              <span v-if="goalByID.has(task.goalId ?? 0)" class="goal-label" :title="goalByID.get(task.goalId ?? 0)?.title"><span class="goal-badge-name">{{ goalByID.get(task.goalId ?? 0)?.title }}</span></span>
              <span v-if="carried(task) && !done" class="carry-label" :title="t('Geplant für ') + dateLabel(task.day!)">{{ t('Überfällig') }}</span>
              <Repeat2 v-if="task.seriesId" :size="13" class="muted" :aria-label="t('Serienaufgabe')" />
              <span v-if="activeTask === task.id" class="live-label"><i></i>{{ stopwatch((tracked.get(task.id) ?? 0) + liveDuration) }}</span>
              <span v-else-if="tracked.get(task.id)" class="muted">{{ stopwatch(tracked.get(task.id)!) }}</span>
            </div>
            <div class="task-controls">
              <div v-if="inbox && !done && today" class="schedule-split">
                <button type="button" :disabled="busy" :title="t('Heute einplanen')" @click="move(task, today)">{{ t('Heute') }}</button>
                <button type="button" :disabled="busy" :aria-label="t('Tag auswählen')" :title="t('Tag auswählen')" aria-haspopup="dialog" @click="error = ''; scheduling = task"><CalendarDays :size="15" /></button>
              </div>
              <button v-if="timer && canTrack(task)" class="icon-button task-timer"
                      :aria-label="activeTask === task.id ? t('Timer pausieren') : t('Timer starten')" :title="activeTask === task.id ? t('Timer pausieren') : t('Timer starten und Fokus öffnen')"
                      :disabled="busy || !!timerError" @click="track(task)"><Pause v-if="activeTask === task.id" :size="16" /><Play v-else :size="16" /></button>
            </div>
            <button type="button" class="icon-button task-order" :aria-label="t('Aufgabenmenü: ') + task.title" :title="t('Aufgabenmenü')"
                    :aria-expanded="openMenu === task.id" :aria-controls="openMenu === task.id ? 'task-actions-' + task.id : undefined"
                    @click="openMenu = openMenu === task.id ? undefined : task.id"><Ellipsis :size="17" /></button>
            <div v-if="openMenu === task.id" :id="'task-actions-' + task.id" class="task-order-actions">
              <button type="button" class="task-menu-button action-button" :disabled="busy" @click="openFromMenu($event, task)"><Settings2 :size="15" /> {{ t('Einstellungen') }}</button>
              <button v-if="carried(task) && !done" type="button" class="task-menu-button action-button" :disabled="busy" @click="closeTaskMenu($event); move(task, today!)"><Plus :size="15" /> {{ t('Für heute einplanen') }}</button>
              <template v-if="sort === 'plan' && !carried(task) && visible(day, done, unassigned).filter(item => item.day === day).length > 1">
                <button type="button" class="task-menu-button action-button" :disabled="busy || index === 0"
                        @click="moveFromMenu($event, task, -1)"><ArrowUp :size="15" /> {{ t('Nach oben') }} <span class="sr-only">verschieben</span></button>
                <button type="button" class="task-menu-button action-button" :disabled="busy || index >= visible(day, done, unassigned).filter(item => item.day === day).length - 1"
                        @click="moveFromMenu($event, task, 1)"><ArrowDown :size="15" /> {{ t('Nach unten') }} <span class="sr-only">verschieben</span></button>
              </template>
              <button type="button" class="task-menu-button action-button" :disabled="busy" @click="archiveFromMenu($event, task)"><Archive :size="15" /> {{ t('Archivieren') }}</button>
              <button type="button" class="task-menu-button delete-link action-button" :disabled="busy" @click="openFromMenu($event, task, true)"><Trash2 :size="15" /> {{ t('Löschen') }}</button>
            </div>
          </li>
          <li v-else key="preview" class="drop-preview" aria-hidden="true" :style="{ '--drop-height': Math.max(40, drag?.height ?? 40) + 'px' }">
            <span>{{ drag?.task.title }}</span>
          </li>
          </template>
          </TransitionGroup>
        </component>
      </template>
      </component>
      </template>
      <WeekDayActivity v-if="weekView && day && eventsByDay.has(day)" :events="eventsByDay.get(day)!" />
    </section>
  </div>
  <section v-if="inbox" id="planner-side" class="panel inbox-schedule" :class="{ 'is-dragging': !!drag }" aria-labelledby="inbox-schedule-heading">
    <header class="inbox-schedule-heading">
      <h2 id="inbox-schedule-heading">{{ t('Nächste sieben Tage') }}</h2>
      <span class="muted">{{ t('Aufgaben auf einen Tag ziehen') }}</span>
    </header>
    <ol class="inbox-schedule-days">
      <li v-for="item in inboxDays" :key="item.day" class="inbox-schedule-day" :data-schedule-day="item.day"
          :class="{ 'schedule-today': item.day === today, 'schedule-target': previewFor(item.day, false) || previewFor(item.day, true) }"
          @dragenter="dragOver($event, item.day)" @dragover="dragOver($event, item.day)" @dragleave="dragLeave($event, item.day)" @drop="drop($event, item.day)">
        <header class="schedule-date">
          <strong>{{ item.day === today ? t('Heute') : dateLabel(item.day, { weekday: 'short' }) }}</strong>
          <time :datetime="item.day">{{ dateLabel(item.day, { day: 'numeric', month: 'short' }) }}</time>
        </header>
        <div class="schedule-preview">
          <div v-if="previewFor(item.day, false) || previewFor(item.day, true)" class="schedule-insert"><Plus :size="13" /><span>{{ drag?.task.title }}</span></div>
          <ul v-if="item.tasks.length">
            <li v-for="task in item.tasks" :key="task.id" :class="['goal-' + (goalByID.get(task.goalId ?? 0)?.color ?? 'neutral'), { 'scheduled-done': !!task.completedAt }]" :title="task.title">
              <span class="schedule-task-dot"></span><span>{{ task.title }}</span>
            </li>
          </ul>
          <span v-else class="muted schedule-empty">{{ t('Frei') }}</span>
        </div>
      </li>
    </ol>
  </section>
  <section v-if="todayView && plan" id="planner-side" class="panel activity-panel">
    <div class="activity-header">
      <h2>{{ t('Zeitachse') }}</h2>
      <div class="actions">
        <RouterLink class="icon-button" :to="{ name: 'log', query: { ansicht: 'tag', tag: plan.day } }" :aria-label="t('Im Kalender öffnen')" :title="t('Im Kalender öffnen')"><ArrowUpRight :size="18" /></RouterLink>
      </div>
    </div>
    <p v-if="activityError" class="notice" role="status">{{ t(activityError) }} <button class="secondary compact" @click="loadActivity">{{ t('Erneut laden') }}</button></p>
    <Timeline v-if="activity" ref="todayTimeline" :window="activity" :zone="zone" compact
              @select="entry => router.push({ name: 'log', query: { ansicht: 'tag', tag: plan!.day, buchung: String(entry.id) } })" />
    <p v-else-if="!activityError" class="muted empty-tasks" role="status">{{ t('Buchungen werden geladen …') }}</p>
  </section>
  </div>
  <p v-else-if="!error && !readError" role="status">{{ t('Lädt …') }}</p>
</template>
