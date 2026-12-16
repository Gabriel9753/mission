<script setup lang="ts">
import { locale, t } from '../../shared/i18n/language'
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import EditorDialog from '../../shared/ui/EditorDialog.vue'
import { RouterLink } from 'vue-router'
import { Plus } from '@lucide/vue'
import { dateLabel, duration, type CalendarDay, type Entry, type TimeWindow } from '../../shared/planner'

const props = defineProps<{ window: TimeWindow; zone: string; compact?: boolean; bookable?: boolean }>()
const emit = defineEmits<{ select: [Entry]; 'book-day': [string]; 'book-range': [start: number, end: number] }>()

const minute = 60_000
const hour = 60 * minute
const now = ref(Date.parse(props.window.now))
let baseline = performance.now()
let ticker: ReturnType<typeof setInterval>
watch(() => props.window.now, instant => {
  baseline = performance.now()
  now.value = Date.parse(instant)
})
const clock = computed(() => new Intl.DateTimeFormat(locale(), {
  timeZone: props.zone, hour: '2-digit', minute: '2-digit', hourCycle: 'h23',
}))

function currentTime() { return Date.parse(props.window.now) + performance.now() - baseline }

function blocks(day: CalendarDay) {
  const start = Date.parse(day.start)
  const end = Date.parse(day.end)
  const active = props.window.running
  const entries = active ? [...props.window.entries, active] : props.window.entries
  const parts = entries.map(entry => {
    const running = entry === active
    return { entry, start: Math.max(start, Date.parse(entry.start)), end: Math.min(end, running ? now.value : Date.parse(entry.end)), running }
  }).filter(part => part.start < part.end).sort((a, b) => a.start - b.start)
  const gap = props.bookable ? (props.window.mergeMinutes ?? 0) * minute : 0
  const groups: Array<typeof parts> = []
  for (const part of parts) {
    const group = groups.at(-1)
    const previous = group?.at(-1)
    if (group && previous && gap > 0 && previous.entry.timed && part.entry.timed &&
        previous.entry.taskId === part.entry.taskId && previous.entry.goalId === part.entry.goalId &&
        part.start >= previous.end && part.start - previous.end <= gap) {
      group.push(part)
    } else groups.push([part])
  }
  return groups.map(parts => {
    const { entry, start } = parts[0]!
    const { end, running } = parts.at(-1)!
    const seconds = parts.reduce((sum, part) => sum + Math.floor((part.end - part.start) / 1000), 0)
    const range = clock.value.format(start) + '–' + clock.value.format(end)
    const timeLabel = parts.length === 1 ? range : range + ' · ' + duration(seconds)
    const notes = [...new Set(parts.map(p => p.entry.note || p.entry.taskNote).filter(Boolean))].join('\n')
    return { entry, start, end, running, parts, timeLabel, notes, liveLink: running && parts.length === 1 }
  })
}

type Block = ReturnType<typeof blocks>[number]
const selectedId = ref<number>()
const selectedBlock = computed(() => selectedId.value === undefined ? undefined :
  columns.value.flatMap(column => column.blocks).find(block => block.entry.id === selectedId.value))
function openBlock(block: Block) {
  if (block.parts.length > 1) selectedId.value = block.entry.id
  else if (!block.running) emit('select', block.entry)
}
function editPart(entry: Entry) {
  selectedId.value = undefined
  emit('select', entry)
}

const columns = computed(() => {
  const days = props.window.days.map(day => ({
    day, start: Date.parse(day.start), hours: (Date.parse(day.end) - Date.parse(day.start)) / hour,
    blocks: blocks(day),
  }))
  const unusual = days.some(day => day.hours !== 24)
  const starts = days.flatMap(day => day.blocks.map(block => (block.start - day.start) / hour))
  const ends = days.flatMap(day => day.blocks.map(block => (block.end - day.start) / hour))
  const first = Math.floor(Math.min(Infinity, ...starts))
  const last = Math.ceil(Math.max(0, ...ends))
  // The Today panel prioritizes the interval containing actual work.
  const currentHour = days[0] ? (now.value - days[0].start) / hour : 12
  const from = unusual || !props.compact ? 0 : Math.max(0, Math.min(8, Math.floor(currentHour), first - 1))
  const to = unusual ? Math.max(...days.map(day => day.hours)) : !props.compact
    ? 24 : Math.min(24, Math.max(21, Math.ceil(currentHour + .1), last + 1))
  return days.map(day => ({
    ...day, from, to, unusual,
    ticks: Array.from({ length: Math.ceil(to - from) }, (_, index) => from + index),
  }))
})
const ruler = computed(() => columns.value[0]?.unusual ? undefined : columns.value[0])
const region = ref<HTMLElement>()
type Column = (typeof columns.value)[number]
type Selection = {
  column: Column; grid: HTMLElement; pointer: number; origin: number
  lower: number; upper: number; anchor: number; edge: number; moved: boolean
}
const selection = ref<Selection>()

function pointerTime(event: PointerEvent, grid: HTMLElement, column: Column) {
  const bounds = grid.getBoundingClientRect()
  const fraction = Math.max(0, Math.min(1, (event.clientY - bounds.top) / bounds.height))
  return column.start + (column.from + fraction * (column.to - column.from)) * hour
}

function snap(time: number, column: Column, lower: number, upper: number) {
  const interval = 15 * minute
  const nearest = column.start + Math.round((time - column.start) / interval) * interval
  return Math.max(lower, Math.min(upper, nearest))
}

function beginRange(event: PointerEvent, column: Column) {
  if (!props.bookable || !event.isPrimary || event.button !== 0 || event.pointerType === 'touch' || selection.value ||
      (event.target instanceof Element && event.target.closest('.timeline-entry'))) return
  const grid = event.currentTarget as HTMLElement
  const instant = pointerTime(event, grid, column)
  const latest = currentTime()
  const end = Math.min(Date.parse(column.day.end), latest)
  const completed = column.blocks.filter(block => !block.running)
  const activeStart = column.blocks.find(block => block.running)?.start ?? (props.window.running ? Date.parse(props.window.running.start) : Infinity)
  if (instant >= Math.min(end, activeStart) || completed.some(block => block.start <= instant && instant < block.end)) return
  const lower = Math.ceil(Math.max(column.start, ...completed.filter(block => block.end <= instant).map(block => block.end)) / minute) * minute
  const upper = Math.floor(Math.min(end, activeStart, ...completed.filter(block => block.start >= instant).map(block => block.start)) / minute) * minute
  if (upper - lower < minute) return
  const anchor = snap(instant, column, lower, upper)
  event.preventDefault()
  grid.setPointerCapture(event.pointerId)
  selection.value = { column, grid, pointer: event.pointerId, origin: event.clientY, lower, upper, anchor, edge: anchor, moved: false }
}

function moveRange(event: PointerEvent) {
  const drag = selection.value
  if (!drag || drag.pointer !== event.pointerId) return
  drag.moved ||= Math.abs(drag.origin - event.clientY) >= 4
  drag.edge = snap(pointerTime(event, drag.grid, drag.column), drag.column, drag.lower, drag.upper)
}

function cancelRange(event: PointerEvent) {
  if (selection.value?.pointer === event.pointerId) selection.value = undefined
}

function finishRange(event: PointerEvent) {
  const drag = selection.value
  if (!drag || drag.pointer !== event.pointerId) return
  moveRange(event)
  selection.value = undefined
  const start = Math.min(drag.anchor, drag.edge)
  const end = Math.max(drag.anchor, drag.edge)
  if (drag.moved && start < end) emit('book-range', start, end)
}

const marked = computed(() => {
  const drag = selection.value
  if (!drag?.moved || drag.edge === drag.anchor) return
  return { day: drag.column.day.date, start: Math.min(drag.anchor, drag.edge), end: Math.max(drag.anchor, drag.edge) }
})

function jumpToNow() {
  const container = region.value
  const marker = container?.querySelector('.timeline-now')
  if (!container || !marker) return
  if (props.compact) {
    container.scrollTop += marker.getBoundingClientRect().top - container.getBoundingClientRect().top - container.clientHeight * .58
  } else {
    marker.scrollIntoView({ block: 'center', inline: 'center' })
  }
}
defineExpose({ jumpToNow })
onMounted(() => {
  ticker = setInterval(() => { now.value = currentTime() }, 5000)
  if (props.compact) jumpToNow()
})
onUnmounted(() => clearInterval(ticker))

function rowPosition(tick: number, from: number, to: number) {
  return (tick - from) / (to - from) * 100 + '%'
}

function offset(instant: number, start: number, from: number, to: number) {
  return ((instant - start) / hour - from) / (to - from) * 100
}

function position(start: number, end: number, midnight: number, from: number, to: number) {
  const top = offset(start, midnight, from, to)
  const bottom = offset(end, midnight, from, to)
  return { top: top + '%', height: bottom - top + '%' }
}
function blockTitle(title: string, time: string, note?: string) {
  const text = note?.trim() ?? ''
  return title + ' · ' + time + (text ? '\n\n' + text.slice(0, 320) + (text.length > 320 ? '…' : '') : '')
}
</script>

<template>
  <EditorDialog v-if="selectedBlock" :title="selectedBlock.entry.taskTitle" @close="selectedId = undefined">
    <p class="muted hint">{{ t('Einzelne Buchungen · Pausen zählen nicht zur Arbeitszeit') }}</p>
    <template v-for="part in selectedBlock.parts" :key="part.entry.id">
      <RouterLink v-if="part.running" class="button secondary" :to="{ name: 'focus' }">
        {{ clock.format(part.start) }} – {{ t('Jetzt') }} · {{ t('Fokus öffnen') }}
      </RouterLink>
      <button v-else type="button" class="secondary interval" @click="editPart(part.entry)">
        <span>{{ clock.format(part.start) }}–{{ clock.format(part.end) }} · {{ duration((part.end - part.start) / 1000) }}</span>
        <small v-if="part.entry.note">{{ part.entry.note }}</small>
      </button>
    </template>
  </EditorDialog>
  <div ref="region" :class="compact ? 'timeline-scroll timeline-compact' : 'timeline-page'" role="region" :aria-label="t('Zeitachse')" tabindex="0"
       @keydown.esc="selection = undefined">
    <div class="timeline" :class="{ 'timeline-week': columns.length > 1 }">
      <div v-if="ruler" class="timeline-ruler" aria-hidden="true">
        <div v-if="!compact" class="timeline-day-heading"></div>
        <div class="timeline-grid" :style="{ '--rows': ruler.to - ruler.from }">
          <div v-for="tick in ruler.ticks" :key="tick" class="timeline-tick" :style="{ top: rowPosition(tick, ruler.from, ruler.to) }">
            <span>{{ clock.format(ruler.start + tick * hour) }}</span>
          </div>
        </div>
      </div>
      <section v-for="column in columns" :key="column.day.date"
               :class="['timeline-day', { 'timeline-today': now >= column.start && now < Date.parse(column.day.end), 'timeline-unusual': column.unusual }]"
               :aria-label="dateLabel(column.day.date, { weekday: 'long', day: 'numeric', month: 'long' })">
        <header v-if="!compact" class="timeline-day-heading" :class="{ 'has-day-action': bookable }">
          <component :is="bookable ? 'button' : 'div'" :type="bookable ? 'button' : undefined" class="timeline-day-action"
                     :disabled="bookable && column.start >= now" :aria-label="bookable ? t('Zeit nachtragen für ') + dateLabel(column.day.date) : undefined"
                     :title="bookable && column.start < now ? t('Zeit nachtragen') : undefined" @click="bookable && emit('book-day', column.day.date)">
            <strong>{{ dateLabel(column.day.date, { weekday: 'short', day: 'numeric' }) }}</strong>
            <span>{{ column.day.goalSeconds || column.day.otherSeconds ? duration(column.day.goalSeconds + column.day.otherSeconds) : '' }}</span>
            <Plus v-if="bookable && column.start < now" :size="13" class="timeline-day-add" aria-hidden="true" />
          </component>
        </header>
        <div class="timeline-grid" :class="{ 'timeline-selectable': bookable && column.start < now }" :style="{ '--rows': column.to - column.from }"
             @pointerdown="beginRange($event, column)" @pointermove="moveRange" @pointerup="finishRange" @pointercancel="cancelRange" @lostpointercapture="cancelRange">
          <div v-for="tick in column.ticks" :key="tick" :class="['timeline-tick', { 'is-outside': tick >= column.hours }]"
               :style="{ top: rowPosition(tick, column.from, column.to) }">
            <span v-if="column.unusual && tick < column.hours">{{ clock.format(column.start + tick * hour) }}</span>
          </div>
          <div v-if="now >= column.start + column.from * hour && now < Math.min(Date.parse(column.day.end), column.start + column.to * hour)"
               class="timeline-now" :style="{ top: offset(now, column.start, column.from, column.to) + '%' }" :title="t('Jetzt')">
            <time :datetime="new Date(now).toISOString()">{{ clock.format(now) }}</time>
          </div>
          <div v-if="marked && marked.day === column.day.date" class="timeline-range"
               :style="position(marked.start, marked.end, column.start, column.from, column.to)" aria-hidden="true">
            <span>{{ clock.format(marked.start) }}–{{ clock.format(marked.end) }}</span>
          </div>
          <component :is="block.liveLink ? RouterLink : 'button'" v-for="block in column.blocks" :key="block.entry.id"
                     :to="block.liveLink ? { name: 'focus' } : undefined"
                     :type="block.liveLink ? undefined : 'button'"
                     :class="['timeline-entry', 'goal-' + (block.entry.goalColor ?? 'neutral'), {
                       'live-entry': block.running,
                       'short-entry': block.end - block.start < 24 * minute,
                       'single-line-entry': block.end - block.start < 42 * minute,
                     }]"
                     :style="position(block.start, block.end, column.start, column.from, column.to)"
                     :title="blockTitle(block.entry.taskTitle, block.timeLabel, block.notes)"
                     :aria-label="`${block.entry.taskTitle} · ${block.timeLabel}`"
                     @click="openBlock(block)">
            <strong>{{ block.entry.taskTitle }}</strong>
            <span>{{ block.timeLabel }}</span>
          </component>
        </div>
      </section>
    </div>
  </div>
</template>

<style scoped>
.interval { text-align: start; padding: .8rem; }
.interval small { display: block; overflow: hidden; white-space: nowrap; text-overflow: ellipsis; color: var(--muted); }
</style>
