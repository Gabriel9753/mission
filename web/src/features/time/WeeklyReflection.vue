<script setup lang="ts">
import { computed, reactive, ref, useId, watch } from 'vue'
import { ArrowUpRight, Check, Compass, Feather, Flag, Save } from '@lucide/vue'
import { api } from '../../app/session'
import { editingSession, type Reflection, type ReflectionDraft } from '../../app/editingSession'
import { t } from '../../shared/i18n/language'

const props = defineProps<{ week: string; reflection: Reflection; switching: boolean }>()
const prompts = [
  { key: 'wins', title: 'Was lief gut?', placeholder: 'Fortschritte und sichtbare Ergebnisse', icon: ArrowUpRight },
  { key: 'obstacles', title: 'Was hat mich aufgehalten?', placeholder: 'Blockaden und Ablenkungen', icon: Compass },
  { key: 'nextSteps', title: 'Was ändere ich nächste Woche?', placeholder: 'Ein konkreter nächster Schritt', icon: Flag },
] as const

const id = useId()
const form = ref<HTMLFormElement>()
const drafts = editingSession().reflections
const entry = drafts.get(props.week) ?? reactive<ReflectionDraft>({ text: { ...props.reflection }, stored: props.reflection, saving: false, saved: false, error: '' })
const answered = computed(() => prompts.filter(({ key }) => entry.text[key].trim()).length)
const dirty = computed(() => prompts.some(({ key }) => entry.text[key] !== entry.stored[key]))
const hasSavedText = computed(() => prompts.some(({ key }) => entry.stored[key].trim()))
const encoder = new TextEncoder()
const limit = 2048
const lengths = computed(() => Object.fromEntries(prompts.map(({ key }) => [key, encoder.encode(entry.text[key]).length])))
const tooLong = computed(() => prompts.some(({ key }) => lengths.value[key]! > limit))
const status = computed(() => {
  if (entry.saving) return 'Speichert …'
  if (dirty.value) return 'Ungespeicherte Änderungen'
  return entry.saved || hasSavedText.value ? 'Gespeichert' : ''
})

function remember() {
  if (entry.saving || dirty.value) drafts.set(props.week, entry)
  else drafts.delete(props.week)
}

watch(() => props.reflection, next => {
  if (entry.saving) return
  if (!dirty.value) entry.text = { ...next }
  entry.stored = next
  remember()
}, { immediate: true })

function edited() {
  entry.saved = false
  entry.error = ''
  remember()
}

async function save() {
  if (entry.saving || props.switching || !dirty.value || tooLong.value) return
  const submitted = { ...entry.text }
  entry.saving = true
  entry.error = ''
  remember()
  try {
    await api('/review', { week: props.week, ...submitted })
    entry.stored = submitted
    entry.saved = !dirty.value
  } catch (reason) {
    entry.error = (reason as Error).message
  } finally {
    entry.saving = false
    remember()
  }
}

function shortcut(event: KeyboardEvent) {
  if (event.isComposing || event.repeat || event.shiftKey || event.altKey || !(event.ctrlKey || event.metaKey)) return
  event.preventDefault()
  void save()
}

function focus() {
  const fields = Array.from(form.value?.querySelectorAll('textarea') ?? [])
  const next = fields.find(field => !field.value.trim()) ?? fields[0]
  form.value?.scrollIntoView({ block: 'start' })
  next?.focus({ preventScroll: true })
  next?.scrollIntoView({ block: 'nearest' })
}

defineExpose({ focus })
</script>

<template>
  <form ref="form" class="panel weekly-journal" :aria-labelledby="id + '-title'" :inert="switching"
        @submit.prevent="save" @input="edited" @keydown.enter="shortcut" @keydown.s="shortcut">
    <header class="journal-heading">
      <span class="journal-icon" aria-hidden="true"><Feather :size="19" /></span>
      <h2 :id="id + '-title'">{{ t('Reflexion') }}</h2>
      <span class="journal-progress">{{ answered }} / {{ prompts.length }} {{ t('beantwortet') }}</span>
    </header>
    <div class="journal-questions">
      <div v-for="prompt in prompts" :key="prompt.key" class="journal-question" :class="{ answered: entry.text[prompt.key].trim() }">
        <label :for="id + '-' + prompt.key"><component :is="entry.text[prompt.key].trim() ? Check : prompt.icon" :size="17" aria-hidden="true" />{{ t(prompt.title) }}</label>
        <div class="journal-answer">
          <textarea :id="id + '-' + prompt.key" v-model="entry.text[prompt.key]" rows="4" :maxlength="limit"
                    :placeholder="t(prompt.placeholder)" :aria-invalid="lengths[prompt.key]! > limit || undefined"
                    :aria-describedby="lengths[prompt.key]! > 1600 ? id + '-limit-' + prompt.key : undefined"></textarea>
          <small v-if="lengths[prompt.key]! > 1600" :id="id + '-limit-' + prompt.key" class="journal-limit"
                 :class="{ 'journal-invalid': lengths[prompt.key]! > limit }">{{ lengths[prompt.key] }} / {{ limit }} Bytes</small>
        </div>
      </div>
    </div>
    <footer class="journal-footer">
      <p v-if="entry.error" class="journal-invalid" role="alert">{{ t(entry.error) }}</p>
      <p v-else-if="tooLong" class="journal-invalid" role="status">{{ t('Kürze den Text, um ihn zu speichern.') }}</p>
      <span v-else class="journal-state" role="status"><Check v-if="status === 'Gespeichert'" :size="15" aria-hidden="true" />{{ t(status) }}</span>
      <button type="submit" class="primary action-button" :disabled="entry.saving || !dirty || tooLong"
              :aria-keyshortcuts="'Control+Enter Meta+Enter Control+S Meta+S'" :title="t('Strg / ⌘') + ' + Enter'">
        <Save :size="16" aria-hidden="true" />{{ t('Reflexion speichern') }}
      </button>
    </footer>
  </form>
</template>
