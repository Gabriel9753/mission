<script setup lang="ts">
import ModuleHeading from '../../../shared/ui/ModuleHeading.vue'
import { t } from '../../../shared/i18n/language'
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { onBeforeRouteLeave, onBeforeRouteUpdate, RouterLink, useRoute, useRouter } from 'vue-router'
import { Archive, ArchiveRestore, ArrowDownWideNarrow, ArrowRight, CalendarDays, CalendarPlus, Check, Circle, Ellipsis, Filter, Folder, FolderPlus, FolderInput, Inbox, Layers, Lightbulb, List, MessageSquarePlus, Pencil, Pin, Search, Trash2, Users } from '@lucide/vue'
import { account, api, ApiError, usePageRead } from '../../../app/session'
import { orderBy, useAction, wallTime } from '../../../shared/planner'
import IdeaStamps from './IdeaStamps.vue'
import EditorDialog from '../../../shared/ui/EditorDialog.vue'
import EmptyState from '../../../shared/ui/EmptyState.vue'
import { recordTaskTitle } from '../../planning/taskSuggestions'
import { editingSession } from '../../../app/editingSession'
import ActionFeedback from '../../../shared/ui/ActionFeedback.vue'
import IdeaComposer from './IdeaComposer.vue'
import CaptureStatus from '../../capture/CaptureStatus.vue'
import { captureDelivery } from '../../capture/captureQueue'
import { ideaLinks, searchLibrary, working, type Idea, type IdeaCollection } from '../ideaLibrary'
import IdeaContent from './IdeaContent.vue'
import IdeaMarginalia from './IdeaMarginalia.vue'
import IdeaDetail from './IdeaDetail.vue'
import OptionMenu from '../../../shared/ui/OptionMenu.vue'
import IdeasCalendar from './IdeasCalendar.vue'
import IdeaCollections from './IdeaCollections.vue'
import CollectionSharing from './CollectionSharing.vue'
import { ideaComposerRequest } from '../../../app/navigation'

const router = useRouter()
const route = useRoute()
const read = usePageRead()
const { busy, error, run } = useAction()
const ideas = ref<Idea[]>()
const collections = ref<IdeaCollection[]>()
const sharing = ref<IdeaCollection>()
const newCollection = ref<string>()
function createCollection() {
  const title = newCollection.value?.trim()
  if (!title) return
  void run(async () => {
    const { id } = await api<{ id: number }>('/ideas/collections', { action: 'save', title })
    newCollection.value = undefined
    await loadCollections()
    chooseScope(String(id))
  })
}
const collectionError = ref('')
const scope = computed(() => {
  const value = route.query.collection
  return typeof value === 'string' && (value === 'all' || value === 'inbox' || value === 'overview' || /^[1-9]\d{0,14}$/.test(value)) ? value : 'all'
})
const overview = computed(() => scope.value === 'overview')
const inArchive = computed(() => route.query.archiv === '1')
const activeCollection = computed(() => collections.value?.find(collection => String(collection.id) === scope.value))
const missingCollection = computed(() => !!collections.value && /^\d/.test(scope.value) && !activeCollection.value)
const inboxOption = { value: 'inbox', label: 'Ideen-Inbox' }
const collectionOptions = computed(() => (collections.value ?? []).map(collection => ({
    value: String(collection.id), label: collection.title, literal: true,
    group: collection.archived ? 'Archivierte Collections' : 'Collections',
})))
const scopeOptions = computed(() => [
  inboxOption, { value: 'all', label: 'Alle Ideen' }, ...collectionOptions.value,
])
function moveOptions(idea: Idea) {
  return [inboxOption, ...collectionOptions.value.filter(option => option.value === String(idea.collectionId) ||
    collections.value?.some(collection => String(collection.id) === option.value && collection.canAdd && !collection.archived))]
}
const scopeIcon = computed(() => scope.value === 'inbox' ? Inbox : scope.value === 'all' ? Layers : Folder)
const showComposer = computed(() => !overview.value && !inArchive.value && !showCalendar.value &&
  (!/^\d/.test(scope.value) || !!activeCollection.value?.canAdd && !activeCollection.value.archived))
const { idea: text, ideaFiles: files } = editingSession()
const removing = ref<Idea>()
const rememberDelete = ref(false)
const skipDeleteConfirm = computed(() => account.value?.skipIdeaDeleteConfirm === true)
const viewed = ref<Idea>()
const detail = ref<InstanceType<typeof IdeaDetail>>()
const viewProblem = ref('')
const selected = computed(() => typeof route.query.idee === 'string' && /^\d+$/.test(route.query.idee) ? Number(route.query.idee) : 0)
const expanded = ref<number>()
const composer = ref<InstanceType<typeof IdeaComposer>>()
const status = ref('')
const archivedIdea = ref<number>()
const query = ref('')
const kind = ref<'' | 'link' | 'image' | 'pdf'>('')
const results = ref<Map<number,number>>()
const searchVersion = ref(0)
const searching = ref(false)
const showDone = ref(false)
const showMargin = ref(localStorage.getItem('mission.idea-margin') !== 'off')
const activeNote = ref<number>()
watch(showMargin, value => {
  localStorage.setItem('mission.idea-margin', value ? 'on' : 'off')
  if (!value) activeNote.value = undefined
})
const sort = ref<'updated' | 'new' | 'old' | 'title' | 'expiry'>('updated')
const showCalendar = ref(false)
const calendarReady = ref(false)
const contentOptions = [
  { value: '', label: 'Alle Inhalte' }, { value: 'link', label: 'Links' },
  { value: 'image', label: 'Bilder und GIFs' }, { value: 'pdf', label: 'PDFs' },
] as const
const sortOptions = [
  { value: 'updated', label: 'Zuletzt aktualisiert' },
  { value: 'new', label: 'Neueste zuerst' }, { value: 'old', label: 'Älteste zuerst' },
  { value: 'title', label: 'Alphabetisch' }, { value: 'expiry', label: 'Bald im Archiv' },
] as const
const filtered = computed(() => {
  const term = query.value.trim().toLowerCase()
  const hits = results.value
  return (ideas.value ?? []).filter(idea => {
    if (!inArchive.value && !showDone.value && idea.completed && !idea.pinned && !term) return false
    const links = ideaLinks(idea)
    if (kind.value === 'link' && !links.length) return false
    if (kind.value === 'image' && !idea.files?.some(file => file.mime.startsWith('image/'))) return false
    if (kind.value === 'pdf' && !idea.files?.some(file => file.mime === 'application/pdf')) return false
    if (!term) return true
    return idea.summary?.toLowerCase().includes(term) || idea.notes?.some(note => note.body.toLowerCase().includes(term)) ||
      (hits ? hits.has(idea.id) : [idea.title, idea.body, ...links.flatMap(link => [link.title, link.description, link.summary]),
        ...(idea.files ?? []).map(file => file.name + ' ' + file.summary)]
      .some(value => value?.toLowerCase().includes(term))
      )
  }).sort((a, b) => {
    const relevance = hits ? (hits.get(a.id) ?? hits.size) - (hits.get(b.id) ?? hits.size) : 0
    const pinned = Number(b.pinned) - Number(a.pinned)
    if (relevance || pinned) return relevance || pinned
    if (sort.value === 'expiry') return Date.parse(a.expiresAt) - Date.parse(b.expiresAt)
    if (sort.value === 'updated') {
      return Date.parse(b.updatedAt || b.createdAt) - Date.parse(a.updatedAt || a.createdAt) ||
        Date.parse(b.createdAt) - Date.parse(a.createdAt) || b.id - a.id
    }
    return orderBy(sort.value, { title: a.title || a.link?.title || a.body, createdAt: a.createdAt }, { title: b.title || b.link?.title || b.body, createdAt: b.createdAt })
  })
})
const doneCount = computed(() => ideas.value?.filter(idea => idea.completed && !idea.pinned).length ?? 0)
let refresh: ReturnType<typeof setInterval>
let cardClick: ReturnType<typeof setTimeout>
let readVersion = 0
let viewVersion = 0
let lastPoll = 0
let collectionVersion = 0

async function loadCollections() {
  const version = ++collectionVersion
  try {
    const data = await read<IdeaCollection[]>('/ideas/collections')
    if (version === collectionVersion) {
      collectionError.value = ''
      collections.value = data ?? []
    }
  } catch (cause) {
    if (version === collectionVersion) collectionError.value = (cause as Error).message
  }
}

function chooseScope(value?: string) {
  if (!value || value === scope.value && !inArchive.value) return
  void router.push({ name: 'ideas', query: { collection: value === 'all' ? undefined : value } })
}

function toggleArchive() {
  void router.push({ name: 'ideas', query: { ...route.query, archiv: inArchive.value ? undefined : '1' } })
}

async function load() {
  const version = ++readVersion
  if (overview.value) return
  const next = (await read<Idea[]>('/ideas?collection=' + scope.value + (inArchive.value ? '&archived=1' : ''))) ?? []
  if (version !== readVersion) return
  const previous = ideas.value ?? []
  if (next.length !== previous.length || next.some((idea, index) => {
    const before = previous[index]
    if (!before || idea.id !== before.id || idea.updatedAt !== before.updatedAt || idea.summary !== before.summary || working(idea) !== working(before)) return true
    const oldLinks = ideaLinks(before)
    const links = ideaLinks(idea)
    return links.length !== oldLinks.length || links.some((link, index) => {
      const old = oldLinks[index]
      return link.id !== old?.id || link.processed !== old?.processed || link.title !== old?.title || link.summary !== old?.summary
    })
  })) searchVersion.value++
  ideas.value = next
}
async function loadViewed() {
  const id = selected.value
  const version = ++viewVersion
  if (!id) { viewed.value = undefined; return }
  viewProblem.value = ''
  try {
    const idea = await read<Idea>('/ideas/item?id=' + id)
    if (version === viewVersion) viewed.value = idea
  } catch (cause) {
    if (version === viewVersion) {
      if (cause instanceof ApiError && cause.status === 404) viewed.value = undefined
      viewProblem.value = (cause as Error).message
    }
  }
}
watch(selected, () => { clearTimeout(cardClick); viewed.value = undefined; activeNote.value = undefined; void loadViewed() }, { immediate: true })
onBeforeRouteLeave(() => detail.value?.flush())
onBeforeRouteUpdate((to, from) => to.query.idee !== from.query.idee ? detail.value?.flush() : undefined)
watch([scope, inArchive], async () => {
  clearTimeout(cardClick)
  showCalendar.value = false
  expanded.value = undefined
  activeNote.value = undefined
  archivedIdea.value = undefined
  status.value = ''
  error.value = ''
  ideas.value = undefined
  void loadCollections()
  await load().catch(cause => { error.value = (cause as Error).message })
  await nextTick(focusComposer)
})
watch(showComposer, shown => { if (shown) void nextTick(focusComposer) })

watch([query, searchVersion, scope, inArchive], ([value], _, cleanup) => {
  results.value = undefined
  const term = value.trim()
  searching.value = !!term
  if (!term || overview.value) { searching.value = false; return }
  const controller = new AbortController()
  const timer = setTimeout(async () => {
    try {
      const response = await searchLibrary(term, inArchive.value ? 'archive' : 'ideas', 'idea', 0, controller.signal, false, scope.value)
      if (!controller.signal.aborted) results.value = new Map(response.hits.map((hit,i) => [Number(hit.ref),i]))
    } catch { /* The matching text already in this view is still usable. */ }
    finally { if (!controller.signal.aborted) searching.value = false }
  }, 400)
  cleanup(() => { clearTimeout(timer); controller.abort() })
})

function ideaCaptured(direct: boolean) {
  archivedIdea.value = undefined
  if (direct) {
    status.value = 'Idee festgehalten.'
    void load().catch(() => {})
    void loadCollections()
  }
}

function openIdea(id: number, edit = false) {
  if (selected.value || removing.value) return
  void router.push({ name: 'ideas', query: { ...route.query, idee: id, bearbeiten: edit ? '1' : undefined } })
}

function toggleCalendar() {
  calendarReady.value = true
  showCalendar.value = !showCalendar.value
  if (!showCalendar.value) void nextTick(focusComposer)
}

function focusComposer() {
  if (!selected.value && !removing.value && showComposer.value) composer.value?.focus()
}

function requestComposer() {
  if (overview.value || inArchive.value || activeCollection.value && (!activeCollection.value.canAdd || activeCollection.value.archived) || missingCollection.value) {
    chooseScope('inbox')
    return
  }
  showCalendar.value = false
  void nextTick(focusComposer)
}

function clickCard(event: MouseEvent, idea: Idea) {
  clearTimeout(cardClick)
  const card = event.currentTarget as HTMLElement
  if (!(event.target instanceof Element) || event.target.closest('a,button,input,textarea,select,label,[contenteditable]') ||
      event.detail > 1 || event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) return
  const selection = document.getSelection()
  if (selection && !selection.isCollapsed && selection.containsNode(card, true)) return
  if (!event.target.closest('.idea-card-body')) {
    openIdea(idea.id)
    return
  }
  cardClick = setTimeout(() => {
    const current = document.getSelection()
    if (!current || current.isCollapsed || !current.containsNode(card, true)) openIdea(idea.id)
  }, 260)
}

function detailSaved(idea: Idea) {
  viewVersion++
  readVersion++
  viewed.value = idea
  ideas.value = ideas.value?.map(item => item.id === idea.id ? idea : item)
  searchVersion.value++
  void loadCollections()
}

function moveIdea(idea: Idea, target?: string) {
  if (!idea.canMove || !target || target === String(idea.collectionId ?? 'inbox')) return
  void run(async () => {
    if (selected.value === idea.id && !await detail.value?.flush()) return
    await api('/ideas/collection', { id: idea.id, collectionId: target === 'inbox' ? null : Number(target) })
    status.value = target === 'inbox' ? 'In die Ideen-Inbox verschoben.' : 'In die Collection verschoben.'
    expanded.value = undefined
    await Promise.all([load(), loadCollections(), selected.value === idea.id ? loadViewed() : undefined])
    if (!selected.value && document.activeElement === document.body) {
      await nextTick()
      const card = document.getElementById('idea-card-' + idea.id)
      if (card) card.focus({ preventScroll: true })
      else focusComposer()
    }
  })
}

function openNote(idea: Idea) {
  showMargin.value = true
  activeNote.value = idea.id
}

function closeNote(id: number) {
  if (activeNote.value !== id) return
  activeNote.value = undefined
  void nextTick(() => document.getElementById('idea-note-' + id)?.focus({ preventScroll: true }))
}

function noteChanged() {
  void load().catch(() => {})
  void loadCollections()
  if (selected.value) void loadViewed()
}

function closeView() {
  return router.replace({ name: 'ideas', query: { ...route.query, idee: undefined, bearbeiten: undefined } })
}

function askDelete(idea: Idea) {
  if (!idea.canManage || busy.value || removing.value) return
  error.value = ''
  rememberDelete.value = false
  removing.value = idea
  if (skipDeleteConfirm.value) deleteIdea()
}

function deleteIdea() {
  const idea = removing.value
  if (!idea) return
  const skip = skipDeleteConfirm.value
  const remember = !skip && rememberDelete.value
  const owner = account.value?.captureKey
  const next = filtered.value[filtered.value.findIndex(item => item.id === idea.id) + 1]
  void run(async () => {
    const openEditor = selected.value === idea.id ? detail.value : undefined
    try {
      await nextTick()
      await openEditor?.settleAutosave()
      await api('/ideas/delete', { id: idea.id, remember })
    } catch (cause) {
      if (skip) removing.value = undefined
      throw cause
    }
    readVersion++
    openEditor?.resetDraft()
    removing.value = undefined
    const current = account.value
    if (remember && current && current.captureKey === owner) {
      account.value = { ...current, skipIdeaDeleteConfirm: true }
    }
    status.value = 'Idee gelöscht.'
    archivedIdea.value = undefined
    if (selected.value === idea.id) {
      viewVersion++
      await nextTick()
      await closeView()
    }
    if (ideas.value) ideas.value = ideas.value.filter(item => item.id !== idea.id)
    void loadCollections()
    searchVersion.value++
    if (activeNote.value === idea.id) activeNote.value = undefined
    await nextTick()
    const target = next && next.id !== idea.id ? document.getElementById('idea-card-' + next.id) : null
    if (target) target.focus({ preventScroll: true })
    else composer.value?.focus()
  })
}

function refreshVisibleIdeas() {
  if (document.hidden || busy.value) return
  lastPoll = Date.now()
  void load().catch(() => {})
  void loadCollections()
  if (selected.value) void loadViewed()
}

watch(captureDelivery, event => {
  if (event?.kind !== 'idea') return
  void load().catch(() => {})
  void loadCollections()
})

function closeActions(id: number) {
  if (expanded.value !== id) return
  expanded.value = undefined
  void nextTick(() => document.getElementById('idea-actions-' + id)?.focus({ preventScroll: true }))
}

function change(idea: Idea, action: 'pin' | 'check' | 'archive', state: boolean) {
  void run(async () => {
    await api('/ideas/state', { id: idea.id, action, state })
    archivedIdea.value = action === 'archive' && state ? idea.id : undefined
    status.value = action === 'archive' ? (state ? 'Idee archiviert.' : 'Wiederhergestellt') : action === 'pin' ? (state ? 'Idee angepinnt.' : 'Pin entfernt.') : (state ? 'Idee abgehakt.' : 'Idee wieder geöffnet.')
    await load()
    void loadCollections()
    if ((action === 'archive' || action === 'check') && !filtered.value.some(item => item.id === idea.id)) {
      expanded.value = undefined
      await nextTick()
      composer.value?.focus()
    }
  })
}

function undoArchive() {
  const id = archivedIdea.value
  if (!id) return
  const origin = document.activeElement
  void run(async () => {
    await api('/ideas/state', { id, action: 'archive', state: false })
    archivedIdea.value = undefined
    status.value = 'Wiederhergestellt'
    await load()
    void loadCollections()
    await nextTick()
    if (document.activeElement === origin || document.activeElement === document.body) {
      const target = document.getElementById('idea-actions-' + id)
      if (target) target.focus({ preventScroll: true })
      else composer.value?.focus()
    }
  })
}

function convert(idea: Idea, today: boolean) {
  void run(async () => {
    const day = today ? wallTime(new Date().toISOString(), account.value?.timezone ?? 'Europe/Berlin').slice(0, 10) : null
    const task = await api<{ id: number; title: string }>('/ideas/convert', { id: idea.id, day })
    recordTaskTitle(task.title)
    archivedIdea.value = undefined
    status.value = today ? 'Aufgabe für heute eingeplant.' : 'Aufgabe in der Inbox erstellt.'
    await load()
    if (filtered.value.some(item => item.id === idea.id)) closeActions(idea.id)
    else {
      expanded.value = undefined
      await nextTick()
      composer.value?.focus()
    }
  })
}

onMounted(() => {
  focusComposer()
  window.addEventListener(ideaComposerRequest, requestComposer)
  document.addEventListener('visibilitychange', refreshVisibleIdeas)
  void run(load)
  void loadCollections()
  refresh = setInterval(() => {
    if (document.hidden || busy.value) return
    const expired = Date.now() - lastPoll > 60_000
    if (selected.value && (expired || viewed.value && working(viewed.value))) void loadViewed()
    if (ideas.value?.some(working) || expired) {
      lastPoll = Date.now()
      void load().catch(() => {})
      void loadCollections()
    }
  }, 3500)
})
onUnmounted(() => {
  clearInterval(refresh)
  clearTimeout(cardClick)
  window.removeEventListener(ideaComposerRequest, requestComposer)
  document.removeEventListener('visibilitychange', refreshVisibleIdeas)
})
</script>

<template>
  <div class="capture-page idea-library">
    <div class="page-heading product-heading idea-heading collection-heading">
      <div class="collection-heading-copy">
        <ModuleHeading>{{ overview ? t('Collections') : activeCollection?.title ?? t('Ideen') }}</ModuleHeading>
        <p v-if="activeCollection?.description">{{ activeCollection.description }}</p>
        <p v-if="activeCollection && !activeCollection.owner" class="collection-archived-label"><Users :size="13" />{{ t('Geteilt von') }} {{ activeCollection.ownerName }} ·
          {{ t(activeCollection.canAdd && activeCollection.canEdit ? 'Lesen, hinzufügen und bearbeiten' : activeCollection.canEdit ? 'Lesen und bearbeiten' : activeCollection.canAdd ? 'Lesen und hinzufügen' : 'Nur lesen') }}
        </p>
        <p v-if="activeCollection?.archived" class="collection-archived-label"><Archive :size="13" />{{ t('Archivierte Collection') }}</p>
      </div>
      <div class="actions">
        <button v-if="!overview" type="button" class="secondary action-button" @click="newCollection = ''; error = ''"><FolderPlus :size="16" />{{ t('Neue Collection') }}</button>
        <OptionMenu v-if="!overview && !missingCollection" :model-value="scope" :label="t('Ideenansicht wechseln')"
                    :options="scopeOptions" :icon="scopeIcon" :searchable="scopeOptions.length > 9" @update:model-value="chooseScope" />
        <button type="button" class="secondary action-button" :aria-pressed="overview" @click="chooseScope(overview ? 'all' : 'overview')">
          <Inbox v-if="overview" :size="16" /><Folder v-else :size="16" />{{ t(overview ? 'Alle Ideen' : 'Collections') }}
        </button>
        <button v-if="activeCollection?.owner" type="button" class="secondary action-button" @click="sharing = activeCollection">
          <Users :size="16" />{{ t('Freigeben') }}
        </button>
        <button v-if="!overview && !inArchive && !missingCollection" type="button" class="secondary action-button" :aria-pressed="showCalendar" @click="toggleCalendar">
          <List v-if="showCalendar" :size="16" /><CalendarDays v-else :size="16" />{{ t(showCalendar ? 'Liste' : 'Kalender') }}
        </button>
        <button v-if="!overview && !missingCollection" type="button" class="secondary action-button" :aria-pressed="inArchive" @click="toggleArchive">
          <ArchiveRestore v-if="inArchive" :size="16" /><Archive v-else :size="16" />{{ t(inArchive ? 'Aktive Ideen' : 'Archiv') }}
        </button>
      </div>
    </div>
    <p v-if="collectionError" class="notice collection-state" role="alert">{{ t(collectionError) }}
      <button type="button" class="secondary compact" @click="loadCollections">{{ t('Erneut versuchen') }}</button>
    </p>
    <EditorDialog v-if="newCollection !== undefined" :title="t('Neue Collection')" :submit-label="t('Collection erstellen')" :disabled="!newCollection.trim()" :busy="busy" :error="error" @submit="createCollection" @close="newCollection = undefined">
      <input v-model="newCollection" autofocus required maxlength="120" :placeholder="t('Name der Collection')" :aria-label="t('Name der Collection')">
    </EditorDialog>
    <IdeaCollections v-if="overview" :collections="collections" @changed="loadCollections" @share="sharing = $event" />
    <CollectionSharing v-if="sharing" :key="sharing.id" :collection="sharing" @close="sharing = undefined" @changed="loadCollections" />
    <EmptyState v-else-if="missingCollection" :icon="Folder" :title="t('Diese Collection ist nicht verfügbar.')">
      <button type="button" class="secondary compact" @click="chooseScope('overview')">{{ t('Collections') }}</button>
    </EmptyState>
    <IdeaComposer v-show="showComposer" ref="composer" v-model="text" v-model:files="files" :collection-id="activeCollection?.id"
                  @saved="ideaCaptured" @edit="captureDelivery = undefined; status = ''" />
    <CaptureStatus v-if="!overview && !missingCollection" />
    <IdeaDetail v-if="selected" :key="selected" ref="detail" :idea="viewed"
                :problem="viewProblem || (removing ? '' : error)" :busy="busy" :confirming-delete="removing?.id === selected"
                @close="closeView" @saved="detailSaved" @changed="noteChanged" @delete="askDelete">
      <template v-if="viewed?.canMove" #collection>
        <OptionMenu class="idea-detail-collection" :model-value="String(viewed.collectionId ?? 'inbox')" :options="moveOptions(viewed)" :icon="FolderInput"
                    :label="t('Idee verschieben')" :title="t('Idee verschieben')" :disabled="busy" @update:model-value="moveIdea(viewed, $event)" />
      </template>
    </IdeaDetail>
    <EditorDialog v-if="removing && !skipDeleteConfirm" class="settings-confirm" :title="t('Idee löschen')" :submit-label="t('Endgültig löschen')"
                  :busy="busy" :error="error" @close="removing = undefined; error = ''" @submit="deleteIdea">
      <p>{{ t('Die Idee, ihre Anhänge und Randnotizen werden dauerhaft gelöscht.') }}</p>
      <label class="inline-field"><input v-model="rememberDelete" type="checkbox" :disabled="busy">{{ t('Auswahl merken und künftig direkt löschen') }}</label>
    </EditorDialog>
    <p v-if="error && !removing && !selected" class="notice" role="alert">{{ t(error) }}</p>
    <ActionFeedback :message="t(status)" :undoable="!!archivedIdea" :busy="busy" @undo="undoArchive" />
    <IdeasCalendar v-if="calendarReady && !overview && !inArchive && !missingCollection" v-show="showCalendar" :key="scope" :revision="searchVersion" :collection="scope" />
    <div v-if="!overview && !missingCollection" v-show="!showCalendar" class="idea-feed">
    <div v-if="ideas?.length" class="capture-toolbar idea-feed-toolbar">
      <label class="history-search"><Search :size="16" aria-hidden="true" /><input v-model="query" type="search" maxlength="128" :aria-label="t('Ideen durchsuchen')" :placeholder="t('Ideen durchsuchen')"></label>
      <div class="idea-feed-controls">
        <OptionMenu v-model="kind" :label="t('Nach Inhalt filtern')" :options="contentOptions" :icon="Filter" />
        <OptionMenu v-model="sort" :label="t('Ideen sortieren')" :options="sortOptions" :icon="ArrowDownWideNarrow" />
        <button v-if="doneCount && !inArchive" type="button" class="idea-done-filter" :aria-pressed="showDone" :title="t('Abgehakte zeigen')"
                @click="showDone = !showDone"><Check :size="14" />{{ t('Abgehakt') }} <span>{{ doneCount }}</span></button>
        <label class="idea-margin-switch"><input v-model="showMargin" type="checkbox" role="switch"><span aria-hidden="true"></span>{{ t('Randnotizen') }}</label>
      </div>
    </div>
    <ul v-if="filtered.length" class="capture-list idea-list" :aria-busy="searching">
      <li v-for="idea in filtered" :key="idea.id" class="idea-with-margin">
      <article :id="'idea-card-' + idea.id" class="panel capture-item idea-item creation-row" :class="{ 'checked-idea': idea.completed, 'pinned-idea': idea.pinned }"
               tabindex="0" aria-keyshortcuts="Enter" :aria-label="t('Idee öffnen') + ' · ' + (idea.title || idea.link?.title || idea.body || idea.files?.[0]?.name || t('Idee')).split('\n')[0]?.slice(0, 100)"
               @click="clickCard($event, idea)" @keydown.enter.self.prevent="openIdea(idea.id)" @keydown.esc="closeActions(idea.id)">
        <button v-if="idea.canEdit" class="icon-button capture-check" :aria-label="idea.completed ? t('Idee wieder öffnen') : t('Idee abhaken')" :disabled="busy" @click="change(idea, 'check', !idea.completed)">
          <Check v-if="idea.completed" :size="18" /><Circle v-else :size="18" />
        </button>
        <span v-else class="icon-button capture-check idea-readonly-status" :aria-label="t(idea.completed ? 'Abgehakt' : 'Offen')">
          <Check v-if="idea.completed" :size="18" /><Circle v-else :size="18" />
        </span>
        <div class="capture-copy idea-copy creation-heading">
          <IdeaStamps :created="idea.createdAt" :updated="idea.updatedAt" />
          <div class="idea-card-body">
            <IdeaContent :idea="idea" />
            <RouterLink v-if="scope === 'all' && idea.collectionId && collections?.some(collection => collection.id === idea.collectionId)"
                        class="collection-badge" :to="{ name: 'ideas', query: { collection: idea.collectionId, archiv: inArchive ? '1' : undefined } }">
              <Folder :size="12" />{{ collections.find(collection => collection.id === idea.collectionId)?.title }}
            </RouterLink>
            <div v-if="idea.taskId" class="idea-meta">{{ t('Als Aufgabe übernommen') }}</div>
          </div>
        </div>
        <div class="capture-item-actions">
          <button v-if="idea.canEdit" :id="'idea-note-' + idea.id" type="button" class="icon-button" :aria-label="t('Randnotiz hinzufügen')" :title="t('Randnotiz hinzufügen')" @click="openNote(idea)"><MessageSquarePlus :size="16" /></button>
          <button v-if="idea.canEdit" class="icon-button" :aria-label="idea.pinned ? t('Pin entfernen') : t('Idee anpinnen')" :aria-pressed="idea.pinned" :title="idea.pinned ? t('Pin entfernen') : t('Idee anpinnen')" :disabled="busy" @click="change(idea, 'pin', !idea.pinned)"><Pin :size="16" /></button>
          <button v-if="idea.canManage" type="button" class="icon-button idea-trash" :aria-label="t('Idee löschen')" :title="t('Idee löschen')" :disabled="busy" @click="askDelete(idea)"><Trash2 :size="16" /></button>
          <button v-if="idea.canEdit" :id="'idea-actions-' + idea.id" type="button" class="icon-button" :aria-expanded="expanded === idea.id" :aria-label="t('Ideenaktionen')" :title="t('Ideenaktionen')"
                  :aria-controls="expanded === idea.id ? 'idea-tools-' + idea.id : undefined" @click="expanded = expanded === idea.id ? undefined : idea.id"><Ellipsis :size="18" /></button>
        </div>
        <div v-if="idea.canEdit && expanded === idea.id" :id="'idea-tools-' + idea.id" class="idea-tools">
          <OptionMenu v-if="idea.canMove" :model-value="String(idea.collectionId ?? 'inbox')" :options="moveOptions(idea)" :icon="FolderInput"
                      :label="t('Idee verschieben')" :disabled="busy" @update:model-value="moveIdea(idea, $event)" />
          <button type="button" :disabled="busy" @click="openIdea(idea.id, true)"><Pencil :size="15" />{{ t('Bearbeiten') }}</button>
          <button v-if="idea.canMove && !idea.taskId" type="button" :disabled="busy" @click="convert(idea, false)"><ArrowRight :size="15" />{{ t('Als Aufgabe in die Inbox') }}</button>
          <button v-if="idea.canMove && !idea.taskId" type="button" :disabled="busy" @click="convert(idea, true)"><CalendarPlus :size="15" />{{ t('Als Aufgabe für heute') }}</button>
          <button type="button" :disabled="busy" @click="change(idea, 'archive', !inArchive)">
            <ArchiveRestore v-if="inArchive" :size="15" /><Archive v-else :size="15" />{{ t(inArchive ? 'Wiederherstellen' : 'Archivieren') }}
          </button>
        </div>
      </article>
      <Transition name="idea-annotation">
        <div v-show="showMargin" class="idea-feed-margin" :inert="!showMargin" :aria-hidden="!showMargin || undefined">
          <IdeaMarginalia :idea="idea" :adding="activeNote === idea.id" @changed="noteChanged" @close="closeNote(idea.id)" />
        </div>
      </Transition>
      </li>
    </ul>
    <p v-else-if="searching" class="muted" role="status">{{ t('Suche läuft …') }}</p>
    <EmptyState v-else-if="ideas && !error" :icon="query || kind ? Search : Lightbulb"
                :title="t(query || kind ? 'Keine passenden Ideen.' : inArchive ? 'Keine archivierten Ideen.' : 'Keine offenen Ideen.')">
      <button v-if="query || kind" type="button" class="secondary compact" @click="query = ''; kind = ''">{{ t('Filter zurücksetzen') }}</button>
    </EmptyState>
    <p v-else-if="!error" class="muted" role="status">{{ t('Lädt …') }}</p>
    </div>
  </div>
</template>
