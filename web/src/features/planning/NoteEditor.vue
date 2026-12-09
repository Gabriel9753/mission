<script setup lang="ts">
import { t } from '../../shared/i18n/language'
import { nextTick, ref, useId } from 'vue'
import { Bold, Eye, Italic, Link2, List, Pencil } from '@lucide/vue'
import NoteContent from './NoteContent.vue'

const model = defineModel<string>({ required: true })
const field = ref<HTMLTextAreaElement>()
const preview = ref(false)
const fieldID = useId()

async function insert(prefix: string, fallback: string, suffix = '') {
  const textarea = field.value
  if (!textarea) return
  const start = textarea.selectionStart
  const end = textarea.selectionEnd
  const selected = model.value.slice(start, end) || fallback
  model.value = model.value.slice(0, start) + prefix + selected + suffix + model.value.slice(end)
  await nextTick()
  textarea.focus()
  textarea.setSelectionRange(start + prefix.length, start + prefix.length + selected.length)
}
</script>

<template>
  <div class="field note-editor">
    <label :for="preview ? undefined : fieldID">{{ t('Notizen') }}</label>
    <div class="actions note-tools">
      <button type="button" class="icon-button" :disabled="preview" :aria-label="t('Fett')" :title="t('Fett')" @click="insert('**', 'Text', '**')"><Bold :size="16" /></button>
      <button type="button" class="icon-button" :disabled="preview" :aria-label="t('Kursiv')" :title="t('Kursiv')" @click="insert('*', 'Text', '*')"><Italic :size="16" /></button>
      <button type="button" class="icon-button" :disabled="preview" :aria-label="t('Liste')" :title="t('Liste')" @click="insert('\n- ', 'Listeneintrag')"><List :size="16" /></button>
      <button type="button" class="icon-button" :disabled="preview" aria-label="Link" title="Link" @click="insert('[', 'Linktext', '](https://)')"><Link2 :size="16" /></button>
      <button type="button" class="icon-button note-preview-toggle" :aria-pressed="preview" :aria-label="preview ? t('Notizen bearbeiten') : t('Vorschau')" :title="preview ? t('Bearbeiten') : t('Vorschau')" @click="preview = !preview"><Pencil v-if="preview" :size="16" /><Eye v-else :size="17" /></button>
    </div>
    <textarea v-if="!preview" :id="fieldID" ref="field" v-model="model" rows="4" maxlength="4096" :placeholder="t('Notizen hinzufügen …')"></textarea>
    <div v-else class="note-preview">
      <NoteContent v-if="model" :text="model" />
      <p v-else class="muted">{{ t('Keine Notizen.') }}</p>
    </div>
  </div>
</template>
