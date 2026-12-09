<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { ChevronRight, Folder, Inbox, Link2 } from '@lucide/vue'
import { account } from '../../app/session'
import { t } from '../../shared/i18n/language'
import EditorDialog from '../../shared/ui/EditorDialog.vue'
import { ideaBodyLimit, ideaBodyLimitMessage } from '../library/ideaLibrary'
import { captureOnline, captureOwner, newCapture, saveCapture } from './captureQueue'
import type { PendingCapture } from './captureStorage'
import { quickDraft, webLink } from './captureText'
import { cachedShareSettings, loadShareCollections } from './shareCollections'

const props = defineProps<{ owner: string }>()
const emit = defineEmits<{ saved: []; edit: [] }>()
const cached = cachedShareSettings(props.owner)
const defaultId = account.value?.captureKey === props.owner ? account.value.shareCollectionId : cached.defaultId
const collections = ref(cached.collections?.filter(collection => !collection.archived) ?? [])
const waiting = ref(false)
const loadError = ref('')
const saving = ref(false)
const error = ref('')
const source = computed(() => webLink(quickDraft.source))
const body = computed(() => quickDraft.body.trim())
const tooLong = computed(() => new TextEncoder().encode([body.value, source.value?.href].filter(Boolean).join('\n\n')).length > ideaBodyLimit)
let attempt: PendingCapture | undefined

async function save(collectionId?: number) {
  if (saving.value || captureOwner.value !== props.owner) return
  if (tooLong.value) {
    error.value = ideaBodyLimitMessage
    return
  }
  if (!attempt) attempt = newCapture(props.owner, 'idea', body.value, source.value?.href ?? '', collectionId)
  saving.value = true
  error.value = ''
  try {
    await saveCapture({ ...attempt, collectionId })
    if (captureOwner.value === props.owner) emit('saved')
  } catch (cause) {
    error.value = (cause as Error).message
  } finally {
    saving.value = false
  }
}

async function refresh(signal?: AbortSignal) {
  waiting.value = true
  loadError.value = ''
  try {
    collections.value = (await loadShareCollections(props.owner, signal)).filter(collection => !collection.archived)
  } catch {
    if (!signal?.aborted) loadError.value = 'Collections konnten nicht geladen werden.'
  } finally {
    if (!signal?.aborted) waiting.value = false
  }
}

watch(captureOnline, (online, _, cleanup) => {
  if (!online || defaultId) { waiting.value = false; return }
  const request = new AbortController()
  cleanup(() => request.abort())
  void refresh(request.signal)
}, { immediate: true })

onMounted(() => { if (defaultId) void save(defaultId) })
</script>

<template>
  <div v-if="defaultId" class="shared-save-status">
    <p v-if="error" class="notice" role="alert">{{ t(error) }}</p>
    <p v-else role="status">{{ t('Geteilter Inhalt wird gespeichert …') }}</p>
    <div v-if="error" class="actions">
      <button v-if="!tooLong" type="button" class="secondary compact" @click="save(defaultId)">{{ t('Erneut versuchen') }}</button>
      <button type="button" class="secondary compact" @click="emit('edit')">{{ t('Bearbeiten') }}</button>
    </div>
  </div>
  <EditorDialog v-else class="share-collection-dialog" :title="t('Wohin mit der Idee?')" :error="error" :busy="saving" @close="emit('edit')">
    <div class="shared-source-preview">
      <p v-if="body">{{ body }}</p>
      <small v-if="source"><Link2 :size="14" aria-hidden="true" />{{ source.hostname }}</small>
    </div>
    <div class="share-destination-list" :aria-busy="waiting || saving">
      <button type="button" class="share-destination" autofocus :disabled="saving" @click="save()">
        <Inbox :size="18" aria-hidden="true" /><span>{{ t('Ideen-Inbox') }}</span><ChevronRight :size="15" aria-hidden="true" />
      </button>
      <button v-for="collection in collections" :key="collection.id" type="button" class="share-destination" :disabled="saving" @click="save(collection.id)">
        <Folder :size="18" aria-hidden="true" /><span>{{ collection.title }}</span><ChevronRight :size="15" aria-hidden="true" />
      </button>
    </div>
    <p v-if="saving" class="muted hint" role="status">{{ t('Geteilter Inhalt wird gespeichert …') }}</p>
    <p v-else-if="waiting" class="muted hint" role="status">{{ t('Lädt …') }}</p>
    <div v-else-if="loadError && captureOnline" class="share-load-error">
      <p class="muted hint" role="status">{{ t(loadError) }}</p>
      <button type="button" class="secondary compact" @click="refresh()">{{ t('Erneut versuchen') }}</button>
    </div>
    <button v-if="error && tooLong" type="button" class="secondary compact" @click="emit('edit')">{{ t('Bearbeiten') }}</button>
  </EditorDialog>
</template>

<style scoped>
.share-collection-dialog { max-width: 27rem; }
.shared-source-preview { color: var(--muted); font-size: .86rem; overflow-wrap: anywhere; }
.shared-source-preview p { display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 2; overflow: hidden; }
.shared-source-preview small { display: flex; align-items: center; gap: .4rem; margin-block: .2rem; }
.share-destination-list { display: grid; gap: .35rem; max-height: min(45dvh, 23rem); overflow: auto; padding: 3px; margin: -3px; }
.share-destination {
  display: grid; grid-template-columns: auto minmax(0, 1fr) auto; align-items: center; gap: .6rem;
  min-height: 2.85rem; text-align: start; background: var(--background); color: var(--ink);
}
.share-destination:hover { background: var(--surface-raised); }
.share-destination > span { overflow-wrap: anywhere; }
.share-destination > svg { color: var(--muted); }
.share-load-error, .shared-save-status .actions { display: flex; align-items: center; flex-wrap: wrap; gap: .55rem; }
.shared-save-status { color: var(--muted); font-size: .9rem; }
</style>
