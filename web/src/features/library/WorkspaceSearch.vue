<script setup lang="ts">
import OptionMenu from '../../shared/ui/OptionMenu.vue'
import { computed, ref, watch } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { ArrowUpRight, Search } from '@lucide/vue'
import EmptyState from '../../shared/ui/EmptyState.vue'
import { foundRoute, kindLabel, searchLibrary, type SearchHit, type SearchKind } from './ideaLibrary'
import { t } from '../../shared/i18n/language'

const route = useRoute()
const router = useRouter()
const query = ref(typeof route.query.q === 'string' ? route.query.q : '')
const kind = ref<SearchKind | ''>('')
const types = ['idea','task','goal','review'] as const
const kindOptions = computed(() => [
  { value: '' as const, label: 'Alles' },
  ...types.map(type => ({ value: type, label: kindLabel(type), literal: true })),
])
const hits = ref<SearchHit[]>([])
const searching = ref(false)
const hybrid = ref(false)
const more = ref(false)
const error = ref('')
const revision = ref(0)
const term = computed(() => query.value.trim().slice(0,128))
let scope: AbortController | undefined

watch(() => route.query.q, value => { query.value = typeof value === 'string' ? value : '' })
watch([term,kind,revision], ([value,type],_,cleanup) => {
  const controller = new AbortController()
  scope?.abort()
  scope = controller
  hits.value = []
  error.value = ''
  hybrid.value = false
  more.value = false
  searching.value = !!value
  if (!value) return
  const timer = setTimeout(async () => {
    try {
      const local = await searchLibrary(value,'all',type,0,controller.signal,true)
      if (controller.signal.aborted) return
      hits.value = local.hits.slice(0,40)
      more.value = local.hits.length > 40
      const combined = await searchLibrary(value,'all',type,0,controller.signal)
      if (controller.signal.aborted) return
      hybrid.value = combined.hybrid
      hits.value = combined.hits.slice(0,40)
      more.value = combined.hits.length > 40
    } catch (cause) {
      if (!controller.signal.aborted) error.value = (cause as Error).message
    } finally { if (!controller.signal.aborted) searching.value = false }
  },325)
  cleanup(() => { clearTimeout(timer); controller.abort() })
},{ immediate:true })

async function nextPage() {
  const controller = scope
  if (!controller || searching.value) return
  searching.value = true
  try {
    const next = await searchLibrary(term.value,'all',kind.value,hits.value.length,controller.signal,!hybrid.value)
    if (controller.signal.aborted) return
    hits.value = [...hits.value, ...next.hits.slice(0,40)]
    more.value = next.hits.length > 40
  } catch (cause) {
    if (!controller.signal.aborted) error.value = (cause as Error).message
  } finally { if (!controller.signal.aborted) searching.value = false }
}
</script>

<template>
  <section class="capture-page library-search">
    <div class="page-heading product-heading"><h1>{{ t('Suche') }}</h1></div>
    <form class="panel history-toolbar" @submit.prevent="router.replace({ name: 'search', query: term ? { q: term } : {} })">
      <label class="history-search"><Search :size="18" aria-hidden="true" />
        <input v-model="query" type="search" maxlength="128" :aria-label="t('In Mission suchen')" :placeholder="t('Notizen, Ideen und Aufgaben suchen')" autofocus>
      </label>
      <OptionMenu v-model="kind" :label="t('Art der Einträge')" :options="kindOptions" />
    </form>
    <p v-if="error" class="notice" role="alert">{{ t(error) }} <button class="secondary compact" @click="revision++">{{ t('Neu laden') }}</button></p>
    <ul v-if="hits.length" class="capture-list search-results" :aria-busy="searching">
      <li v-for="hit in hits" :key="hit.kind+hit.ref">
        <RouterLink class="panel search-result" :to="foundRoute(hit)">
          <div>
            <small>{{ kindLabel(hit.kind) }}<template v-if="hit.status === 'archived'"> · {{ t('Archiviert') }}</template></small>
            <strong>{{ hit.title }}</strong><p v-if="hit.details && hit.details !== hit.title">{{ hit.details }}</p>
          </div>
          <span v-if="hit.semantic" class="search-semantic">{{ t('Inhaltlich ähnlich') }}</span>
          <ArrowUpRight :size="16" aria-hidden="true" />
        </RouterLink>
      </li>
    </ul>
    <p v-else-if="searching" class="muted" role="status">{{ t('Suche läuft …') }}</p>
    <EmptyState v-else-if="term && !error" :icon="Search" :title="t('Keine passenden Einträge.')" />
    <button v-if="more" type="button" class="secondary" :disabled="searching" @click="nextPage">{{ t('Mehr anzeigen') }}</button>
  </section>
</template>
