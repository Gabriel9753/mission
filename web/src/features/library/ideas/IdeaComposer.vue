<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { editingSession } from '../../../app/editingSession'
import { Plus } from '@lucide/vue'
import IdeaEditor from './IdeaEditor.vue'
import { captureOnline, captureOwner, newCapture, requestKey, saveCapture } from '../../capture/captureQueue'
import type { PendingCapture } from '../../capture/captureStorage'
import { ideaBodyLimit, ideaBodyLimitMessage, saveIdea } from '../ideaLibrary'
import { t } from '../../../shared/i18n/language'

const emit = defineEmits<{ saved: [direct: boolean]; edit: [] }>()
const props = defineProps<{ collectionId?: number }>()
const title = editingSession().ideaTitle
const body = defineModel<string>({ required: true })
const files = defineModel<File[]>('files', { required: true })
const form = ref<HTMLFormElement>()
const editor = ref<InstanceType<typeof IdeaEditor>>()
const removed = ref<number[]>([])
const keys = new WeakMap<File, string>()
const preview = ref(false)
const saving = ref(false)
const error = ref('')
const text = computed(() => body.value.trim())
const bytes = computed(() => new TextEncoder().encode(body.value).length)
const queueLimit = 4000
const canSave = computed(() => !saving.value && !!captureOwner.value && bytes.value <= ideaBodyLimit && !!(title.value.trim() || text.value || files.value.length))
let capture: PendingCapture | undefined
let uploadKey = ''

watch([title, body, files, () => props.collectionId], () => {
  capture = undefined
  uploadKey = ''
  error.value = ''
  if (!saving.value) emit('edit')
}, { flush: 'sync' })

async function focus() {
  preview.value = false
  await nextTick()
  editor.value?.focus()
}
defineExpose({ focus })

async function toggle() {
  if (saving.value) return
  if (preview.value) await focus()
  else {
    preview.value = true
    await nextTick()
    editor.value?.focusMode()
  }
}

async function save() {
  const owner = captureOwner.value
  if (!owner || !canSave.value) return
  const direct = !!files.value.length || bytes.value > queueLimit
  const root = form.value
  const origin = document.activeElement
  saving.value = true
  error.value = ''
  try {
    if (direct) {
      if (!captureOnline.value) throw new Error('Anhänge und längere Ideen brauchen eine Verbindung. Dein Entwurf bleibt erhalten.')
      await saveIdea(0, body.value, files.value, [], uploadKey ||= requestKey(), keys, props.collectionId, title.value)
    } else {
      if (!capture || capture.owner !== owner) capture = { ...newCapture(owner, 'idea', body.value, '', props.collectionId), title: title.value.trim() }
      await saveCapture(capture)
    }
    if (owner === captureOwner.value) {
      title.value = ''
      body.value = ''
      files.value = []
      emit('saved', direct)
    }
  } catch (cause) {
    error.value = (cause as Error).message
  } finally {
    saving.value = false
    if (root?.getClientRects().length && (root.contains(document.activeElement) || document.activeElement === document.body && root.contains(origin))) {
      await focus()
    }
  }
}

function shortcut(event: KeyboardEvent) {
  if (event.defaultPrevented || event.isComposing || event.altKey || event.shiftKey || !(event.ctrlKey || event.metaKey)) return
  if (event.key === 'Enter' || event.key.toLowerCase() === 's') {
    event.preventDefault()
    if (!event.repeat) void save()
  } else if (event.key.toLowerCase() === 'e') {
    event.preventDefault()
    if (!event.repeat) void toggle()
  }
}
</script>

<template>
  <form ref="form" class="panel idea-new-form" @submit.prevent="save" @keydown="shortcut">
    <input v-model="title" class="idea-title-input" maxlength="240" :disabled="saving" :aria-label="t('Titel')" :placeholder="t('Titel (optional)')">
    <IdeaEditor ref="editor" v-model="body" v-model:preview="preview" v-model:files="files" v-model:removed="removed"
                :keys="keys" :disabled="saving" compact text-id="idea-body" @toggle="toggle" />
    <p v-if="bytes > ideaBodyLimit" class="capture-input-error" role="status">{{ t(ideaBodyLimitMessage) }}</p>
    <p v-if="error" class="capture-input-error" role="alert">{{ t(error) }}</p>
    <div class="capture-form-footer">
      <button class="primary action-button" :disabled="!canSave" aria-keyshortcuts="Control+Enter Meta+Enter Control+S Meta+S" :title="t('Strg / ⌘') + ' + Enter'">
        <Plus :size="17" aria-hidden="true" />{{ t('Idee speichern') }}
      </button>
    </div>
  </form>
</template>
