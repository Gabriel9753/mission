import { shallowRef } from 'vue'
import type { Task } from '../../shared/planner'

type Day = string | null
type DropSlot = { day: Day; before: number | null }

export function useTaskDrag(
  visible: (day: Day, done: boolean, unassigned: boolean) => Task[],
  move: (task: Task, day: Day, before: number | null) => void,
  validAnchor: (task: Task, day: Day) => boolean = () => true,
) {
  const drag = shallowRef<{ task: Task; height: number }>()
  const slot = shallowRef<DropSlot>()

  function end() {
    drag.value = undefined
    slot.value = undefined
  }

  function nextTask(task: Task) {
    const items = visible(task.day, Boolean(task.completedAt), task.goalId == null).filter(item => validAnchor(item, task.day))
    return items[items.findIndex(item => item.id === task.id) + 1]?.id ?? null
  }

  function start(event: DragEvent, task: Task) {
    if (!event.dataTransfer || !(event.currentTarget instanceof HTMLElement)) return
    event.dataTransfer.effectAllowed = 'move'
    event.dataTransfer.setData('text/plain', task.title)
    drag.value = { task, height: event.currentTarget.offsetHeight }
    slot.value = { day: task.day, before: nextTask(task) }
  }

  function over(event: DragEvent, day: Day) {
    const current = drag.value
    if (!current || !(event.currentTarget instanceof HTMLElement)) return
    event.preventDefault()
    if (event.dataTransfer) event.dataTransfer.dropEffect = 'move'

    const column = event.currentTarget
    if (current.task.goalId == null) {
      const lane = column.querySelector<HTMLDetailsElement>('details.unassigned-lane')
      if (lane) lane.open = true
    }
    const list = column.querySelector<HTMLElement>(`[data-task-group="${current.task.completedAt ? 'done' : 'open'}"][data-unassigned="${current.task.goalId == null}"]`)
    let before: number | null = null
    if (list?.getClientRects().length) {
      const top = list.getBoundingClientRect().top
      const preview = list.querySelector<HTMLElement>('.drop-preview')
      if (slot.value?.day === day && preview && event.clientY >= top + preview.offsetTop &&
        event.clientY < top + preview.offsetTop + preview.offsetHeight) return
      // offsetTop uses the destination layout while neighbouring cards animate.
      for (const row of Array.from(list.querySelectorAll<HTMLElement>('[data-task-id]:not(.drag-origin):not([data-carry])'))) {
        if (event.clientY < top + row.offsetTop + row.offsetHeight / 2) {
          before = Number(row.dataset.taskId)
          break
        }
      }
    }
    if (slot.value?.day !== day || slot.value.before !== before) slot.value = { day, before }
  }

  function leave(event: DragEvent, day: Day) {
    if (slot.value?.day !== day || !(event.currentTarget instanceof HTMLElement)) return
    if (event.relatedTarget instanceof Node && event.currentTarget.contains(event.relatedTarget)) return
    const { left, right, top, bottom } = event.currentTarget.getBoundingClientRect()
    if (event.clientX < left || event.clientX > right || event.clientY < top || event.clientY > bottom) {
      slot.value = undefined
    }
  }

  function drop(event: DragEvent, day: Day) {
    const current = drag.value?.task
    const target = slot.value
    if (!current) return
    event.preventDefault()
    end()
    if (!target || target.day !== day || (day === current.day && nextTask(current) === target.before)) return
    move(current, day, target.before)
  }

  function previewFor(day: Day, done: boolean, unassigned?: boolean) {
    return Boolean(drag.value && slot.value?.day === day && done === Boolean(drag.value.task.completedAt) &&
      (unassigned === undefined || unassigned === (drag.value.task.goalId == null)))
  }

  function rows(day: Day, done: boolean, unassigned: boolean): (Task | null)[] {
    const items = visible(day, done, unassigned)
    const target = slot.value
    if (!target || !previewFor(day, done, unassigned)) return items
    const index = items.findIndex(task => task.id === target.before)
    const firstCarry = items.findIndex(task => !validAnchor(task, day))
    const position = index >= 0 ? index : firstCarry >= 0 ? firstCarry : items.length
    // null renders the visible insertion card. The native drag source stays mounted.
    return [...items.slice(0, position), null, ...items.slice(position)]
  }

  return { drag, start, over, leave, end, drop, previewFor, rows }
}
