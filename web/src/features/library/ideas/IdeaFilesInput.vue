<script setup lang="ts">
import { computed, ref, onBeforeUnmount, watch } from 'vue'
import { File as FileIcon, ImagePlus, Paperclip, X } from '@lucide/vue'
import { fileURL, fileSize, fileTypes, type IdeaFile } from '../ideaLibrary'
import { t } from '../../../shared/i18n/language'
import { isIdeaImage, namedIdeaImage } from './ideaImageNames'

const props = defineProps<{ existing?: IdeaFile[]; disabled?: boolean; inline?: boolean; placed?: Set<string>; keys?: WeakMap<File, string> }>()
const emit = defineEmits<{ added: [files: File[]]; place: [file: File | IdeaFile]; discard: [file: File | IdeaFile] }>()
const files = defineModel<File[]>('files', { required: true })
const remove = defineModel<number[]>('remove', { default: () => [] })
const error = ref('')
const picker = ref<HTMLInputElement>()
const saved = computed(() => props.existing?.filter(file => !remove.value.includes(file.id)) ?? [])

const peek = ref<{ image?: string; text?: string; name: string; top: number; left: number }>()
let localURL = ''
function hidePreview() {
  peek.value = undefined
  if (localURL) URL.revokeObjectURL(localURL)
  localURL = ''
}
function showPreview(file: File | IdeaFile, event: Event) {
  hidePreview()
  const bounds = (event.currentTarget as HTMLElement).getBoundingClientRect()
  const top = bounds.top > 260 ? bounds.top - 250 : bounds.bottom + 5
  const left = Math.max(8, Math.min(bounds.left, innerWidth - 308))
  let image: string | undefined
  if (file instanceof File) {
    if (isIdeaImage(file)) image = localURL = URL.createObjectURL(file)
  } else if (file.mime.startsWith('image/')) image = fileURL(file.id)
  const text = file instanceof File ? '' : file.summary || file.excerpt
  peek.value = { image, name: file.name, top, left, text }
}
watch([files, remove, saved], hidePreview)
onBeforeUnmount(hidePreview)

function add(list?: FileList | readonly File[] | null) {
  if (!list?.length || props.disabled) return
  error.value = ''
  const pending = [...files.value]
  let size = [...saved.value, ...pending].reduce((sum, item) => sum + item.size, 0)
  for (const file of Array.from(list)) {
    if (pending.some(item => item.name === file.name && item.size === file.size && item.lastModified === file.lastModified)) continue
    if (!(fileTypes.split(',').includes(file.type) || !file.type && /\.(png|jpe?g|gif|webp|pdf)$/i.test(file.name))) {
      error.value = 'Wähle ein Bild, GIF oder PDF.'
      continue
    }
    if (saved.value.length + pending.length >= 6 || file.size === 0 || file.size > 8 * 1048576 || size + file.size > 24 * 1048576) {
      error.value = 'Erlaubt sind bis zu sechs Bilder, GIFs oder PDFs mit je 8 MB und insgesamt 24 MB.'
      continue
    }
    const accepted = isIdeaImage(file) ? namedIdeaImage(file, [...saved.value, ...pending].map(item => item.name)) : file
    pending.push(accepted)
    size += file.size
  }
  const added = pending.slice(files.value.length)
  if (added.length) {
    files.value = pending
    emit('added', added)
  }
}

function choose(event: Event) {
  const input = event.target as HTMLInputElement
  add(input.files)
  input.value = ''
}
defineExpose({ add })
</script>

<template>
  <div class="idea-file-picker">
    <ul v-if="saved.length || files.length" class="idea-attachment-draft">
      <li v-for="file in saved" :key="file.id" @mouseenter="showPreview(file, $event)" @mouseleave="hidePreview" @focusin="showPreview(file, $event)" @focusout="hidePreview">
        <FileIcon :size="15" aria-hidden="true" /><span>{{ file.name }}</span><small>{{ fileSize(file.size) }}</small>
        <a v-if="file.mime === 'application/pdf'" :href="fileURL(file.id)" target="_blank" rel="noopener">PDF</a>
        <button v-if="inline && file.inlineKey && !placed?.has(file.inlineKey)" type="button" class="icon-button" :disabled="disabled" :aria-label="t('Im Text platzieren') + ' · ' + file.name" :title="t('Im Text platzieren')" @click="emit('place', file)"><ImagePlus :size="15" /></button>
        <button type="button" class="icon-button" :disabled="disabled" :aria-label="t('Anhang entfernen') + ' · ' + file.name" @click="remove = [...remove, file.id]; emit('discard', file)"><X :size="15" /></button>
      </li>
      <li v-for="(file,index) in files" :key="file.name + index" tabindex="0" @mouseenter="showPreview(file, $event)" @mouseleave="hidePreview" @focus="showPreview(file, $event)" @blur="hidePreview">
        <FileIcon :size="15" aria-hidden="true" /><span>{{ file.name }}</span><small>{{ fileSize(file.size) }}</small>
        <button v-if="inline && isIdeaImage(file) && !placed?.has(keys?.get(file) ?? '')" type="button" class="icon-button" :disabled="disabled"
                :aria-label="t('Im Text platzieren') + ' · ' + file.name" :title="t('Im Text platzieren')" @click="emit('place', file)"><ImagePlus :size="15" /></button>
        <button type="button" class="icon-button" :disabled="disabled" :aria-label="t('Anhang entfernen') + ' · ' + file.name" @click="files = files.filter((_,i) => i !== index); emit('discard', file)"><X :size="15" /></button>
      </li>
    </ul>
    <div v-if="peek" class="file-peek panel" :style="{ top: peek.top + 'px', left: peek.left + 'px' }">
      <img v-if="peek.image" :src="peek.image" :alt="peek.name">
      <template v-else><strong>{{ peek.name }}</strong><p>{{ peek.text || 'PDF' }}</p></template>
    </div>
    <input ref="picker" class="idea-file-native" type="file" :accept="fileTypes" multiple :aria-label="t('Dateien auswählen')" :disabled="disabled" @change="choose">
    <button type="button" class="idea-attach-button action-button" :disabled="disabled" @click="picker?.click()"><Paperclip :size="16" />{{ t(inline ? 'Bild oder PDF einfügen' : 'Dateien anhängen') }}</button>
    <span class="muted hint">{{ t('Bilder, GIFs und PDFs') }}</span>
    <p v-if="error" class="capture-input-error" role="alert">{{ t(error) }}</p>
  </div>
</template>

<style scoped>
.file-peek { position: fixed; z-index: 20; width: min(300px, calc(100vw - 16px)); max-height: 245px; overflow: hidden; pointer-events: none; box-shadow: 0 .45rem 1.6rem #0005; padding: .6rem; font-size: .82rem; overflow-wrap: anywhere; }
.file-peek img { width: 100%; max-height: 218px; object-fit: contain; }
</style>
