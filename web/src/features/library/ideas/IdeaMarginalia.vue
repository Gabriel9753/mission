<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { LoaderCircle, MessageSquarePlus, Pencil, RotateCw, Sparkles, StickyNote, Trash2 } from '@lucide/vue'
import { RouterLink } from 'vue-router'
import { api } from '../../../app/session'
import { useAction } from '../../../shared/planner'
import { t } from '../../../shared/i18n/language'
import CreatedStamp from '../../../shared/ui/CreatedStamp.vue'
import IdeaNoteEditor from './IdeaNoteEditor.vue'
import { ideaLinks, type Idea, type IdeaNote, type SourceState } from '../ideaLibrary'

const props = defineProps<{ idea: Idea; adding?: boolean; detail?: boolean; beforeSummary?: () => Promise<boolean> }>()
const emit = defineEmits<{ changed: []; close: [] }>()
const { busy, error, run } = useAction()
const editing = ref<number>()
const body = ref('')
const margin = ref<HTMLElement>()
const deleting = ref<number>()
const modelMissing = 'Richte zuerst ein Modell für Zusammenfassungen unter KI und Suche ein.'
const links = computed(() => ideaLinks(props.idea))
const hasSources = computed(() => !!links.value.length || props.idea.files?.some(file => file.mime === 'application/pdf'))
const sourcePending = computed(() => !!(links.value.some(link => !link.processed) ||
  props.idea.files?.some(file => file.mime === 'application/pdf' && !file.processed)))
const sources = computed(() => {
  const entries: { key: string | number; name: string; data: SourceState; hint?: string }[] = []
  for (const link of links.value) {
    entries.push({ key: 'link-' + (link.id ?? link.url), name: link.title || link.url, data: link, hint: props.idea.canSummarize && link.video && !link.videoReady ? 'Für Videozusammenfassungen ist ein Gemini-Modell unter KI und Suche nötig.' : undefined })
  }
  for (const file of props.idea.files ?? []) {
    if (file.mime === 'application/pdf') entries.push({ key: file.id, name: file.name, data: file })
  }
  return entries.filter(({ data, hint }) => data.summary || data.summaryPending || data.summaryError || hint)
})

function open(note?: IdeaNote) {
  if (!props.idea.canEdit || busy.value) return
  editing.value = note?.id ?? 0
  body.value = note?.body ?? ''
  deleting.value = undefined
  error.value = ''
  void nextTick(() => margin.value?.querySelector('textarea')?.focus())
}

function close() {
  const id = editing.value
  editing.value = undefined
  error.value = ''
  if (id === 0) emit('close')
  void nextTick(() => {
    const selector = id ? '[data-note-edit="' + id + '"]' : '.idea-note-add'
    margin.value?.querySelector<HTMLButtonElement>(selector)?.focus({ preventScroll: true })
  })
}

function save() {
  const id = editing.value
  if (id === undefined) return
  void run(async () => {
    await api('/ideas/note', { ideaId: props.idea.id, id, body: body.value.trim() })
    emit('changed')
    close()
  })
}

function remove(id: number) {
  void run(async () => {
    await api('/ideas/note', { ideaId: props.idea.id, id, delete: true })
    deleting.value = undefined
    emit('changed')
  })
}

function summarize() {
  void run(async () => {
    if (props.beforeSummary && !await props.beforeSummary()) return
    await api('/ideas/summary', { id: props.idea.id })
    emit('changed')
    if (!body.value.trim()) close()
  })
}

function refreshSources() {
  void run(async () => {
    if (props.beforeSummary && !await props.beforeSummary()) return
    await api('/ideas/retry', { id: props.idea.id })
    emit('changed')
  })
}

watch(() => props.adding, adding => { if (adding) open() }, { immediate: true })
watch(() => props.idea.canEdit, allowed => {
  if (!allowed) {
    editing.value = undefined
    deleting.value = undefined
  }
})
</script>

<template>
  <aside v-if="sources.length || idea.notes?.length || idea.summary || idea.summaryPending || idea.summaryError || editing !== undefined || detail" ref="margin"
         class="idea-margin" :aria-label="t('Zusammenfassungen und Randnotizen')">
    <section v-if="idea.summary || idea.summaryPending || idea.summaryError" class="idea-bubble idea-bubble-ai">
      <h3><Sparkles :size="14" aria-hidden="true" />{{ t('Zusammenfassung der Idee') }}</h3>
      <p v-if="idea.summary">{{ idea.summary }}</p>
      <p v-if="idea.summaryPending" class="idea-bubble-status" role="status"><LoaderCircle :size="13" />{{ t('Zusammenfassung wird erstellt …') }}</p>
      <p v-else-if="idea.summaryError" class="idea-bubble-status">{{ t(idea.summaryError) }}</p>
    </section>
    <section v-for="source in sources" :key="source.key" class="idea-bubble idea-bubble-ai">
      <h3><Sparkles :size="14" aria-hidden="true" />{{ t('KI-Zusammenfassung') }}</h3>
      <p v-if="sources.length > 1 && source.name" class="idea-bubble-source">{{ source.name }}</p>
      <p v-if="source.data.summary">{{ source.data.summary }}</p>
      <p v-if="source.data.summaryPending" class="idea-bubble-status" role="status"><LoaderCircle :size="13" />{{ t('Abstract wird erstellt …') }}</p>
      <p v-else-if="source.data.summaryError" class="idea-bubble-status">{{ t(source.data.summaryError) }}</p>
      <p v-else-if="source.hint" class="idea-bubble-status">{{ t(source.hint) }}</p>
    </section>
    <section v-for="note in idea.notes" :key="note.id" class="idea-bubble idea-bubble-note">
      <div class="idea-bubble-heading">
        <h3><StickyNote :size="14" aria-hidden="true" />{{ t('Randnotiz') }} <CreatedStamp :value="note.createdAt" /></h3>
        <div v-if="idea.canEdit && editing !== note.id" class="idea-note-tools">
          <button type="button" class="icon-button" :data-note-edit="note.id" :title="t('Randnotiz bearbeiten')" :aria-label="t('Randnotiz bearbeiten')"
                  :disabled="busy || editing !== undefined" @click="open(note)"><Pencil :size="13" /></button>
          <button type="button" class="icon-button idea-trash" :title="t('Randnotiz löschen')" :aria-label="t('Randnotiz löschen')"
                  :disabled="busy || editing !== undefined" @click="deleting = deleting === note.id ? undefined : note.id"><Trash2 :size="13" /></button>
        </div>
      </div>
      <IdeaNoteEditor v-if="editing === note.id" v-model="body" :busy="busy" :label="t('Randnotiz bearbeiten')"
                      :error="error" @save="save" @cancel="!busy && close()" />
      <p v-else>{{ note.body }}</p>
      <div v-if="deleting === note.id" class="idea-margin-actions">
        <button type="button" class="secondary compact danger" :disabled="busy" @click="remove(note.id)">{{ t('Löschen') }}</button>
        <button type="button" class="secondary compact" @click="deleting = undefined">{{ t('Abbrechen') }}</button>
      </div>
    </section>
    <p v-if="error && editing === undefined" class="notice" role="alert">{{ t(error) }}</p>
    <section v-if="editing === 0" class="idea-bubble idea-bubble-note">
      <h3><StickyNote :size="14" aria-hidden="true" />{{ t('Neue Randnotiz') }}</h3>
      <IdeaNoteEditor v-model="body" :busy="busy" :label="t('Neue Randnotiz')" :error="error" @save="save" @cancel="!busy && close()">
        <template #error><RouterLink v-if="error === modelMissing" :to="{ name: 'account', query: { tab: 'ai' } }">{{ t('KI und Suche') }}</RouterLink></template>
      </IdeaNoteEditor>
      <div v-if="idea.canSummarize" class="idea-margin-actions idea-source-actions">
        <button type="button" class="secondary compact action-button" :disabled="busy || idea.summaryPending" @click="summarize">
          <Sparkles :size="14" />{{ t(idea.summary ? 'Zusammenfassung aktualisieren' : 'Zusammenfassung erstellen') }}
        </button>
        <button v-if="hasSources" type="button" class="secondary compact action-button" :disabled="busy || sourcePending" @click="refreshSources">
          <RotateCw :size="14" />{{ t('Quellen erneut abrufen') }}
        </button>
      </div>
    </section>
    <button v-else-if="detail && idea.canEdit" type="button" class="secondary compact action-button idea-note-add" :disabled="editing !== undefined" @click="open()"><MessageSquarePlus :size="15" />{{ t('Randnotiz hinzufügen') }}</button>
  </aside>
</template>
