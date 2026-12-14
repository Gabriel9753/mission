<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, shallowReactive, watch } from 'vue'
import { Columns2, Bold, Eye, FileText, Heading2, Italic, Link2, List, Palette, Pencil, Quote } from '@lucide/vue'
import IdeaFilesInput from './IdeaFilesInput.vue'
import IdeaText from './IdeaText.vue'
import IdeaImageSuggestions from './IdeaImageSuggestions.vue'
import { ideaImageNameKey, ideaTextColors, renderIdeaText, type InlineImage } from './ideaMarkdown'
import { ideaImageReference, insertIdeaImages, isIdeaImage } from './ideaImageNames'
import { fileURL, ideaBodyLimit, type IdeaFile } from '../ideaLibrary'
import { requestKey } from '../../capture/captureQueue'
import { t } from '../../../shared/i18n/language'

const props = defineProps<{ existing?: IdeaFile[]; disabled?: boolean; attachmentsBusy?: boolean; compact?: boolean; textId?: string; keys: WeakMap<File, string> }>()
const emit = defineEmits<{ toggle: [] }>()
const body = defineModel<string>({ required: true })
const files = defineModel<File[]>('files', { required: true })
const removed = defineModel<number[]>('removed', { required: true })
const field = ref<HTMLTextAreaElement>()
const picker = ref<InstanceType<typeof IdeaFilesInput>>()
const colors = ref<HTMLDetailsElement>()
const modeButton = ref<HTMLButtonElement>()
const livePreview = ref<HTMLElement>()
const imageToReveal = ref('')
const split = ref(false)
const preview = defineModel<boolean>('preview', { default: false })
const objects = shallowReactive(new Map<File, string>())
const images = computed<InlineImage[]>(() => [
  ...(props.existing ?? []).filter(file => file.mime.startsWith('image/') && !removed.value.includes(file.id))
    .map(file => ({ key: file.inlineKey || 'attachment-' + file.id, name: file.name, url: fileURL(file.id) })),
  ...files.value.flatMap(file => {
    const key = props.keys.get(file)
    const url = objects.get(file)
    return key && url ? [{ key, name: file.name, url }] : []
  }),
])
const rendered = computed(() => images.value.length ? renderIdeaText(body.value, images.value) : undefined)
const placement = computed(() => rendered.value?.references)
const previewFiles = computed(() => files.value.filter(file => !placement.value?.has(props.keys.get(file) ?? '')))

function insert(before: string, fallback = '', after = '') {
  const start = field.value?.selectionStart ?? body.value.length
  const end = field.value?.selectionEnd ?? start
  const selection = body.value.slice(start, end)
  const value = before + (selection || fallback) + after
  body.value = body.value.slice(0, start) + value + body.value.slice(end)
  if (!preview.value) void nextTick(() => {
    field.value?.focus({ preventScroll: true })
    const cursor = start + before.length
    field.value?.setSelectionRange(cursor, cursor + (selection || fallback).length)
  })
}

function imageKey(file: File) {
  const existing = props.keys.get(file)
  if (existing) return existing
  const key = requestKey()
  props.keys.set(file, key)
  return key
}

function place(file: File | IdeaFile) {
  addReferences([file.name])
}

function add(files: File[]) {
  const accepted = files.filter(isIdeaImage)
  for (const file of accepted) imageKey(file)
  addReferences(accepted.map(file => file.name))
}

function addReferences(names: string[]) {
  if (!names.length) return
  const inserted = insertIdeaImages(body.value, field.value, names)
  body.value = inserted.body
  imageToReveal.value = names[0] ?? ''
  if (!preview.value) void nextTick(() => {
    field.value?.focus({ preventScroll: true })
    field.value?.setSelectionRange(inserted.caret, inserted.caret)
  })
}

function discard(file: File | IdeaFile) {
  const key = file instanceof File ? props.keys.get(file) : file.inlineKey || 'attachment-' + file.id
  if (key) body.value = body.value.replaceAll('![](mission-image:' + key + ')', '')
  if (!images.value.some(image => image.key !== key && ideaImageNameKey(image.name) === ideaImageNameKey(file.name))) {
    body.value = body.value.replaceAll(ideaImageReference(file.name), '')
  }
}

async function drop(event: DragEvent) {
  if (!event.dataTransfer?.types.includes('Files')) return
  event.preventDefault()
  if (event.type !== 'drop' || props.disabled || props.attachmentsBusy) return
  const dropped = Array.from(event.dataTransfer.files)
  if (preview.value) {
    preview.value = false
    await nextTick()
    field.value?.focus({ preventScroll: true })
    field.value?.setSelectionRange(body.value.length, body.value.length)
  }
  picker.value?.add(dropped)
}

function paste(event: ClipboardEvent) {
  const data = event.clipboardData
  if (!data?.files.length || preview.value) return
  const attachments = Array.from(data.files)
  if (data.getData('text/plain')) {
    setTimeout(() => picker.value?.add(attachments), 0)
  } else {
    event.preventDefault()
    picker.value?.add(attachments)
  }
}

function colorSelection(color: string) {
  if (colors.value) colors.value.open = false
  insert('{' + color + ':', 'Text', '}')
}

function closeColors(event: FocusEvent) {
  if (event.relatedTarget instanceof Node && colors.value?.contains(event.relatedTarget)) return
  if (colors.value) colors.value.open = false
}

function dismissColors() {
  if (!colors.value) return
  colors.value.open = false
  colors.value.querySelector('summary')?.focus()
}

watch(files, live => {
  for (const file of live) {
    if (isIdeaImage(file)) imageKey(file)
    if (!objects.has(file)) objects.set(file, URL.createObjectURL(file))
  }
  for (const [file, url] of objects) {
    if (live.includes(file)) continue
    URL.revokeObjectURL(url)
    objects.delete(file)
  }
}, { immediate: true })
function revealAttachedImage() {
  const name = imageToReveal.value
  const pane = livePreview.value
  if (!name || !pane) return
  const image = Array.from(pane.querySelectorAll('img')).find(item => item.alt === name)
  if (!image) return
  image.loading = 'eager'
  pane.scrollTop += image.getBoundingClientRect().top - pane.getBoundingClientRect().top - 8
  if (image.complete) imageToReveal.value = ''
}
watch([imageToReveal, rendered, livePreview], revealAttachedImage, { flush: 'post' })
onBeforeUnmount(() => objects.forEach(url => URL.revokeObjectURL(url)))
defineExpose({
  focus: () => field.value?.focus({ preventScroll: true }),
  focusMode: () => modeButton.value?.focus({ preventScroll: true }),
})
</script>

<template>
  <div class="idea-editor idea-editor-flat" :class="{ 'idea-editor-compact': compact }" @paste="paste" @dragover="drop" @drop="drop">
    <div class="idea-editor-bar">
      <div class="actions idea-editor-format" role="group" :aria-label="t('Text formatieren')">
        <button type="button" class="icon-button" :disabled="disabled || preview" :aria-label="t('Überschrift')" :title="t('Überschrift')" @click="insert('\n## ', t('Überschrift'))"><Heading2 :size="17" /></button>
        <button type="button" class="icon-button" :disabled="disabled || preview" :aria-label="t('Fett')" :title="t('Fett')" @click="insert('**', 'Text', '**')"><Bold :size="16" /></button>
        <button type="button" class="icon-button" :disabled="disabled || preview" :aria-label="t('Kursiv')" :title="t('Kursiv')" @click="insert('*', 'Text', '*')"><Italic :size="16" /></button>
        <button type="button" class="icon-button" :disabled="disabled || preview" :aria-label="t('Liste')" :title="t('Liste')" @click="insert('\n- ', t('Listeneintrag'))"><List :size="17" /></button>
        <button type="button" class="icon-button" :disabled="disabled || preview" :aria-label="t('Zitat')" :title="t('Zitat')" @click="insert('\n> ', t('Zitat'))"><Quote :size="16" /></button>
        <button type="button" class="icon-button" :disabled="disabled || preview" aria-label="Link" title="Link" @click="insert('[', t('Linktext'), '](https://)')"><Link2 :size="16" /></button>
        <details v-if="!preview && !disabled" ref="colors" class="idea-color-picker" @focusout="closeColors" @keydown.esc.stop.prevent="dismissColors">
          <summary class="icon-button" :aria-label="t('Textfarbe')" :title="t('Textfarbe')"><Palette :size="16" /></summary>
          <div class="idea-color-options" role="group" :aria-label="t('Textfarbe')">
            <button v-for="color in ideaTextColors" :key="color.id" type="button" class="icon-button"
                    :class="'idea-color-' + color.id" :aria-label="t(color.label)" :title="t(color.label)" @click="colorSelection(color.id)"><i></i></button>
          </div>
        </details>
        <button v-else type="button" class="icon-button" :aria-label="t('Textfarbe')" disabled><Palette :size="16" /></button>
      </div>
      <button v-if="!preview" type="button" class="icon-button split-toggle" :aria-pressed="split" :title="t('Live-Vorschau')" :aria-label="t('Live-Vorschau')" @click="split = !split"><Columns2 :size="17" /></button>
      <button ref="modeButton" type="button" class="icon-button idea-mode-toggle" :class="{ 'is-writing': !preview }"
              :aria-label="t(preview ? 'Idee bearbeiten' : 'Leseansicht öffnen')" aria-keyshortcuts="Control+E Meta+E"
              :title="t(preview ? 'Idee bearbeiten' : 'Leseansicht öffnen') + ' · ' + t('Strg / ⌘') + ' E'"
              :disabled="disabled" @click="emit('toggle')"><Pencil v-if="preview" :size="17" /><Eye v-else :size="18" /></button>
    </div>
    <div v-show="!preview" class="idea-writing-area">
      <div class="idea-writing-layout">
        <div class="idea-input-wrap">
          <textarea :id="textId" ref="field" v-model="body" :autofocus="!compact && !preview" :rows="compact ? 5 : 11" :maxlength="ideaBodyLimit" :disabled="disabled"
                    :aria-label="t('Ideeninhalt')" :placeholder="t('Was willst du dir merken?')"></textarea>
          <IdeaImageSuggestions v-model="body" :field="field" :names="images.map(image => image.name)" :disabled="disabled || preview" />
        </div>
        <div v-if="!preview && split" class="idea-live-preview">
          <span class="idea-live-preview-label" aria-hidden="true">{{ t('Vorschau') }}</span>
          <div ref="livePreview" class="idea-live-preview-scroll" role="region" :aria-label="t('Vorschau')" tabindex="0" @load.capture="revealAttachedImage">
            <IdeaText :text="body" :document="rendered" />
          </div>
        </div>
      </div>
    </div>
    <div v-if="preview" class="idea-editor-preview">
      <slot name="preview">
        <IdeaText v-if="body.trim()" :text="body" :document="rendered" />
        <p v-else-if="!previewFiles.length" class="muted">{{ t('Noch kein Text.') }}</p>
        <ul v-if="previewFiles.length" class="idea-attachment-draft idea-preview-files">
          <li v-for="(file, index) in previewFiles" :key="index">
            <FileText :size="15" aria-hidden="true" /><a :href="objects.get(file)" target="_blank" rel="noopener noreferrer">{{ file.name }}</a>
          </li>
        </ul>
      </slot>
    </div>
    <IdeaFilesInput v-if="!preview" ref="picker" v-model:files="files" v-model:remove="removed" :existing="existing" :disabled="disabled || attachmentsBusy"
                    inline :placed="placement" :keys="keys" @added="add" @place="place" @discard="discard" />
  </div>
</template>
