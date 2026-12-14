<script setup lang="ts">
import ModuleHeading from '../../shared/ui/ModuleHeading.vue'
import { t } from '../../shared/i18n/language'
import { computed, onUnmounted, ref, watch } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { Archive, ArrowUpRight, Flag, Lightbulb, ListChecks, RotateCcw, Search } from '@lucide/vue'
import { account, api } from '../../app/session'
import { dateLabel, useAction, wallTime } from '../../shared/planner'
import EmptyState from '../../shared/ui/EmptyState.vue'
import { searchLibrary } from './ideaLibrary'

type HistoryItem = { id: number; kind: 'idea' | 'task' | 'goal'; title: string; details: string; status: 'completed' | 'archived'; at: string; color: string; canEdit: boolean; collectionId: number | null }
const route = useRoute()
const router = useRouter()
const query = ref(typeof route.query.q === 'string' ? route.query.q : '')
watch(() => route.query.q, value => { query.value = typeof value === 'string' ? value : '' })
const results = ref<HistoryItem[]>()
const more = ref(false)
const reading = ref(false)
const readError = ref('')
const restored = ref('')
const { busy, error, run } = useAction()
const types = [{ key: '', label: 'Alles' }, { key: 'idea', label: 'Ideen' }, { key: 'task', label: 'Aufgaben' }, { key: 'goal', label: 'Ziele' }] as const
const kind = computed(() => types.find(type => type.key === route.query.typ)?.key ?? '')
const icons = { idea: Lightbulb, task: ListChecks, goal: Flag }
let timer: ReturnType<typeof setTimeout>
let controller: AbortController | undefined

async function load(append = false) {
  controller?.abort()
  const scope = new AbortController()
  controller = scope
  reading.value = true
  readError.value = ''
  const offset = append ? results.value?.length ?? 0 : 0
  try {
    const term = query.value.trim()
    const rows = term ? (await searchLibrary(term, 'archive', kind.value, offset, scope.signal)).hits.filter(hit => hit.kind !== 'review')
      .map(hit => ({ ...hit, id: Number(hit.ref), color: '', kind: hit.kind as HistoryItem['kind'], status: hit.status as HistoryItem['status'] }))
      : await api<HistoryItem[]>('/history?' + new URLSearchParams({ kind: kind.value, offset: String(offset) }), undefined, scope.signal) ?? []
    if (scope.signal.aborted) return
    more.value = rows.length > 40
    results.value = [...(append ? results.value ?? [] : []), ...rows.slice(0, 40)]
  } catch (cause) {
    if (!scope.signal.aborted) readError.value = (cause as Error).message
  } finally {
    if (scope === controller && !scope.signal.aborted) reading.value = false
  }
}

watch([query, kind], ([term, nextKind], old) => {
  clearTimeout(timer)
  controller?.abort()
  results.value = undefined
  more.value = false
  reading.value = true
  readError.value = ''
  if (!term.trim() || !old?.length || nextKind !== old[1]) void load()
  else timer = setTimeout(() => { void load() }, 375)
}, { immediate: true })
onUnmounted(() => { clearTimeout(timer); controller?.abort() })

function selectKind(type: HistoryItem['kind'] | '') {
  void router.replace({ name: 'history', query: { ...route.query, q: query.value.trim() || undefined, typ: type || undefined } })
}

function restore(item: HistoryItem) {
  void run(async () => {
    if (item.kind === 'idea') await api('/ideas/state', { id: item.id, action: 'archive', state: false })
    if (item.kind === 'task' && item.status === 'archived') await api('/tasks/archive', { id: item.id, archived: false })
    if (item.kind === 'task' && item.status === 'completed') await api('/tasks/complete', { id: item.id, complete: false })
    restored.value = item.title
    await load()
  })
}

function actualDetails(item: HistoryItem) {
  return item.kind === 'idea' && item.details.startsWith(item.title) ? item.details.slice(item.title.length).trim() : item.details.trim()
}
function archiveDate(at: string) {
  return dateLabel(wallTime(at, account.value?.timezone ?? 'Europe/Berlin').slice(0, 10), { day: 'numeric', month: 'short', year: 'numeric' })
}
</script>

<template>
  <div class="capture-page archive-library">
    <div class="archive-content">
      <div class="page-heading product-heading">
        <ModuleHeading>{{ t('Archiv') }}</ModuleHeading>
        <RouterLink class="button secondary action-button" :to="{ name: 'ideas' }"><Lightbulb :size="16" /> {{ t('Ideen') }}</RouterLink>
      </div>
      <div class="panel history-toolbar">
        <label class="history-search"><Search :size="18" /><input v-model="query" type="search" maxlength="128" :aria-label="t('Archiv durchsuchen')" :placeholder="t('Archiv durchsuchen')"></label>
        <div class="segmented" :aria-label="t('Art der Einträge')">
          <button v-for="type in types" :key="type.key" type="button" :aria-pressed="kind === type.key" @click="selectKind(type.key)">{{ t(type.label) }}</button>
        </div>
      </div>
      <p v-if="error || readError" class="notice" role="alert">{{ t(error || readError) }} <button type="button" class="secondary compact" @click="load()">{{ t('Neu laden') }}</button></p>
      <p class="inline-feedback" role="status"><template v-if="restored">{{ t('Wieder geöffnet') }} · {{ restored }}</template></p>
      <ul v-if="results?.length" class="capture-list" :aria-busy="reading">
        <li v-for="item in results" :key="item.kind + item.id" :class="['panel capture-item history-item', 'goal-' + (item.color || 'neutral')]">
          <component :is="icons[item.kind]" :size="18" />
          <details class="capture-copy" v-if="actualDetails(item)">
            <summary>{{ item.title }}</summary>
            <p>{{ actualDetails(item) }}</p>
          </details>
          <div v-else class="capture-copy">
            <strong>{{ item.title }}</strong>
          </div>
          <RouterLink v-if="item.kind === 'goal'" class="button secondary compact" :to="{ name: 'goals', query: { ziel: item.id } }">{{ t('Öffnen') }}</RouterLink>
          <span v-else class="history-actions">
            <RouterLink v-if="item.kind === 'idea'" class="icon-button" :to="{ name: 'ideas', query: { idee: item.id, collection: item.collectionId ?? undefined, archiv: '1' } }"
                        :aria-label="t('Idee ansehen')" :title="t('Idee ansehen')"><ArrowUpRight :size="16" /></RouterLink>
            <button v-if="item.canEdit" class="icon-button" :disabled="busy || reading" :aria-label="t('Wieder öffnen: ') + item.title" :title="t('Wieder öffnen')" @click="restore(item)"><RotateCcw :size="16" /></button>
          </span>
          <small class="archive-meta">{{ item.status === 'archived' ? t('Archiviert') : t('Abgeschlossen') }} · <time :datetime="item.at">{{ archiveDate(item.at) }}</time></small>
        </li>
      </ul>
      <button v-if="more" type="button" class="secondary" :disabled="reading" @click="load(true)">{{ t('Mehr anzeigen') }}</button>
      <EmptyState v-if="!reading && !readError && results && !results.length" :icon="query || kind ? Search : Archive"
                  :title="query || kind ? t('Keine passenden Einträge.') : t('Hier sind noch keine Einträge.')"
                  :detail="!query && !kind ? t('Hier findest du abgeschlossene Aufgaben und Ziele sowie archivierte Ideen.') : undefined">
        <button v-if="query || kind" type="button" class="secondary compact" @click="query = ''; router.replace({ name: 'history' })">{{ t('Filter zurücksetzen') }}</button>
      </EmptyState>
      <p v-else-if="!results && !readError" class="muted" role="status">{{ t('Lädt …') }}</p>
    </div>
  </div>
</template>
