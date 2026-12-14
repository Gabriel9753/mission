<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, useId, watch } from 'vue'
import { Maximize2, Minimize2, Trash2, X } from '@lucide/vue'
import { captureOnline, requestKey } from '../../capture/captureQueue'
import { ApiError } from '../../../app/session'
import { ideaBodyLimit, ideaBodyLimitMessage, saveIdea, type Idea } from '../ideaLibrary'
import { t } from '../../../shared/i18n/language'
import IdeaStamps from './IdeaStamps.vue'
import IdeaContent from './IdeaContent.vue'
import IdeaEditor from './IdeaEditor.vue'
import IdeaMarginalia from './IdeaMarginalia.vue'

const props = defineProps<{ idea?: Idea; problem?: string; busy?: boolean; confirmingDelete?: boolean }>()
const emit = defineEmits<{ close: []; saved: [idea: Idea]; changed: []; delete: [idea: Idea] }>()
const dialog = ref<HTMLDialogElement>()
const editor = ref<InstanceType<typeof IdeaEditor>>()
const heading = useId()
const preview = ref(false)
const fullscreen = ref(false)
const title = ref('')
const savedTitle = ref('')
const draft = ref('')
const saved = ref('')
const files = ref<File[]>([])
const removed = ref<number[]>([])
const keys = new WeakMap<File, string>()
const saving = ref(false)
const attachmentsUnconfirmed = ref(false)
const error = ref('')
const savedOnce = ref(false)
const dirty = computed(() => title.value.trim() !== savedTitle.value || draft.value !== saved.value || files.value.length > 0 || removed.value.length > 0)
const feedback = computed(() => saving.value ? 'Wird gespeichert …' : dirty.value ? 'Ungespeicherte Änderungen' : savedOnce.value ? 'Gespeichert' : '')

type Snapshot = { title: string; body: string; files: File[]; removed: number[]; key: string }
let timer: ReturnType<typeof setTimeout>
let operation: Promise<boolean> | undefined
let attempt: Snapshot | undefined
let pressedOutside = false

watch(() => props.idea, idea => {
  if (!idea || dirty.value || saving.value) return
  const body = idea.body
  if (savedTitle.value !== idea.title) title.value = savedTitle.value = idea.title
  saved.value = body
  draft.value = body
}, { immediate: true })
watch(() => props.idea?.canEdit, allowed => {
  if (!allowed) {
    clearTimeout(timer)
    if (props.idea) preview.value = true
  } else if (!preview.value) void nextTick(() => editor.value?.focus())
})
watch([title, draft, files, removed, captureOnline, () => props.confirmingDelete], () => {
  clearTimeout(timer)
  if (props.idea?.canEdit && (dirty.value || attempt) && captureOnline.value && !props.confirmingDelete) timer = setTimeout(() => { void flush() }, 1500)
  else if (!dirty.value && !attempt) error.value = ''
})

async function storeChanges(id: number) {
  saving.value = true
  error.value = ''
  try {
    while (dirty.value || attempt) {
      if (!captureOnline.value) throw new Error('Offline. Änderungen warten auf eine Verbindung.')
      if (!attempt) {
        const body = draft.value
        if (new TextEncoder().encode(body).length > ideaBodyLimit) throw new Error(ideaBodyLimitMessage)
        if (!body.trim() && !title.value.trim() && !files.value.length && !props.idea?.files?.some(file => !removed.value.includes(file.id))) {
          throw new Error('Gib Text ein oder füge einen Anhang hinzu.')
        }
        attempt = { title: title.value.trim(), body, files: [...files.value], removed: [...removed.value], key: requestKey() }
      }
      const sent = attempt
      attachmentsUnconfirmed.value = !!(sent.files.length || sent.removed.length)
      const idea = await saveIdea(id, sent.body, sent.files, sent.removed, sent.key, keys, undefined, sent.title)
      attempt = undefined
      attachmentsUnconfirmed.value = false
      savedTitle.value = sent.title
      saved.value = sent.body
      files.value = files.value.filter(file => !sent.files.includes(file))
      removed.value = removed.value.filter(file => !sent.removed.includes(file))
      emit('saved', idea)
      savedOnce.value = true
      await nextTick()
    }
    return true
  } catch (cause) {
    if (cause instanceof ApiError && cause.status < 500) {
      attempt = undefined
      attachmentsUnconfirmed.value = false
    }
    error.value = (cause as Error).message
    return false
  } finally {
    saving.value = false
    clearTimeout(timer)
  }
}

async function flush() {
  clearTimeout(timer)
  if (props.confirmingDelete) return false
  if (operation) return operation
  if (!props.idea?.canEdit) return true
  if (!props.idea || !dirty.value && !attempt) return true
  operation = storeChanges(props.idea.id).finally(() => { operation = undefined })
  return operation
}

async function toggleMode() {
  if (!preview.value) {
    if (await flush()) {
      preview.value = true
      await nextTick()
      editor.value?.focusMode()
    }
  } else {
    preview.value = false
    await nextTick()
    editor.value?.focus()
  }
}

function editorShortcut(event: KeyboardEvent) {
  if (!props.idea?.canEdit || event.defaultPrevented || event.isComposing || event.altKey || event.shiftKey ||
      !(event.ctrlKey || event.metaKey)) return
  const key = event.key.toLowerCase()
  if (key !== 'e' && key !== 's') return
  event.preventDefault()
  event.stopPropagation()
  if (event.repeat) return
  if (key === 's') void flush()
  else void toggleMode()
}

async function close() {
  if (await flush()) emit('close')
}

function remove() {
  if (props.idea) emit('delete', props.idea)
}

async function settleAutosave() {
  clearTimeout(timer)
  await operation
}

function backdrop(event: MouseEvent) {
  if (event.target !== dialog.value) return false
  const bounds = dialog.value!.getBoundingClientRect()
  return event.clientX < bounds.left || event.clientX >= bounds.right || event.clientY < bounds.top || event.clientY >= bounds.bottom
}

function startClick(event: PointerEvent) { pressedOutside = backdrop(event) }
function endClick(event: MouseEvent) {
  if (pressedOutside && backdrop(event)) void close()
  pressedOutside = false
}

function resetDraft() {
  attempt = undefined
  attachmentsUnconfirmed.value = false
  title.value = savedTitle.value
  draft.value = saved.value
  files.value = []
  removed.value = []
  error.value = ''
}

function discard() {
  resetDraft()
  emit('changed')
}

function preventUnload(event: BeforeUnloadEvent) {
  if (dirty.value || saving.value || attempt) {
    event.preventDefault()
    event.returnValue = ''
  }
}

onMounted(() => {
  dialog.value?.showModal()
  window.addEventListener('beforeunload', preventUnload)
})
onBeforeUnmount(() => {
  clearTimeout(timer)
  window.removeEventListener('beforeunload', preventUnload)
  dialog.value?.close()
})
defineExpose({ flush, settleAutosave, resetDraft })
</script>

<template>
  <dialog ref="dialog" class="idea-detail" :class="{ fullscreen }" :aria-labelledby="heading" @cancel.prevent="close"
          @pointerdown="startClick" @click="endClick" @keydown="editorShortcut">
    <header class="idea-detail-heading">
      <div class="idea-detail-identity">
        <h2 :id="heading">{{ t('Idee') }}</h2>
        <IdeaStamps v-if="idea" :created="idea.createdAt" :updated="idea.updatedAt" />
      </div>
      <div class="idea-detail-actions">
        <slot name="collection" />
        <button type="button" class="icon-button" :title="t(fullscreen ? 'Vollbild verlassen' : 'Vollbild')" :aria-label="t(fullscreen ? 'Vollbild verlassen' : 'Vollbild')" @click="fullscreen = !fullscreen">
          <Minimize2 v-if="fullscreen" :size="17" /><Maximize2 v-else :size="17" />
        </button>
        <button v-if="idea?.canManage" type="button" class="icon-button idea-trash" :aria-label="t('Idee löschen')" :title="t('Idee löschen')" :disabled="busy" @click="remove"><Trash2 :size="16" /></button>
        <button type="button" class="icon-button" autofocus :aria-label="t('Schließen')" @click="close"><X :size="19" /></button>
      </div>
    </header>
    <template v-if="idea">
      <input v-if="idea.canEdit && !preview" v-model="title" maxlength="240" class="idea-title-input" :placeholder="t('Titel (optional)')" :aria-label="t('Titel')">
      <IdeaEditor v-if="idea.canEdit" ref="editor" v-model="draft" v-model:preview="preview" v-model:files="files" v-model:removed="removed"
                  :existing="idea.files" :keys="keys" :attachments-busy="saving || attachmentsUnconfirmed" @toggle="toggleMode"
                  @keydown.ctrl.enter.prevent="flush" @keydown.meta.enter.prevent="flush">
        <template #preview>
          <IdeaContent :idea="idea" detail />
        </template>
      </IdeaEditor>
      <div v-else class="idea-editor-flat"><div class="idea-editor-preview"><IdeaContent :idea="idea" detail /></div></div>
      <div v-if="idea.canEdit && (!preview || error)" class="idea-save-status">
        <span v-if="error" role="alert">{{ t(error) }}</span>
        <span v-else role="status">{{ t(feedback) }}</span>
        <button v-if="error && dirty" type="button" class="secondary compact" @click="flush">{{ t('Erneut versuchen') }}</button>
        <button v-if="error && dirty" type="button" class="secondary compact" @click="discard">{{ t('Änderungen verwerfen') }}</button>
      </div>
      <p v-if="problem" class="notice idea-detail-placeholder" role="alert">{{ t(problem) }}</p>
      <section class="idea-detail-comments">
        <header><h3>{{ t('Kommentare') }}</h3></header>
        <IdeaMarginalia :idea="idea" :before-summary="flush" detail @changed="emit('changed')" />
      </section>
    </template>
    <p v-else-if="problem" class="notice idea-detail-placeholder" role="alert">{{ t(problem) }}</p>
    <p v-else class="muted idea-detail-placeholder" role="status">{{ t('Lädt …') }}</p>
  </dialog>
</template>
