import { computed, onScopeDispose, ref, watch } from 'vue'
import { useRoute, useRouter, type LocationQueryRaw } from 'vue-router'
import { api } from '../../app/session'

export function usePeriodRoute() {
  const route = useRoute()
  const router = useRouter()
  const name = route.name!
  const preferred = window.matchMedia('(max-width: 42rem)').matches ? 'day' : 'week'
  const active = computed(() => route.name === name)
  const day = computed(() => {
    const value = route.query.tag
    if (typeof value !== 'string' || !/^\d{4}-\d{2}-\d{2}$/.test(value)) return ''
    const instant = new Date(value + 'T12:00:00Z')
    return Number.isFinite(instant.getTime()) && instant.toISOString().startsWith(value) ? value : ''
  })
  const period = computed(() => route.query.ansicht === 'tag' ? 'day' : route.query.ansicht === 'woche' ? 'week' : preferred)
  function select(fields: LocationQueryRaw) {
    if (active.value) return router.push({ name, query: { ...route.query, ...fields } })
  }
  function selectDay(value: string) { return select({ tag: value || undefined }) }
  return { active, day, period, select, selectDay }
}

// Only the most recent selection may update the view, including when using browser history.
export function usePeriodData<T>(path: () => string, display: (data: T | undefined) => void) {
  const readError = ref('')
  const switching = ref(false)
  let displayed = ''
  let pending: AbortController | undefined
  let disposed = false
  async function load() {
    pending?.abort()
    const url = path()
    if (!url || disposed) return
    const controller = new AbortController()
    pending = controller
    readError.value = ''
    switching.value = url !== displayed
    try {
      const data = await api<T>(url, undefined, controller.signal)
      if (controller.signal.aborted || path() !== url) return
      display(data)
      displayed = url
    } catch (cause) {
      if (controller.signal.aborted || path() !== url) return
      if (url !== displayed) {
        display(undefined)
        displayed = ''
      }
      readError.value = (cause as Error).message
    } finally {
      if (pending === controller) switching.value = false
    }
  }
  watch(path, load, { immediate: true })
  onScopeDispose(() => { disposed = true; pending?.abort() })
  return { load, readError, switching }
}
