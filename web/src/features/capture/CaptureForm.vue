<script setup lang="ts">
import { computed, nextTick, onMounted, ref } from 'vue'
import { ArrowRight, Link2, Plus, X } from '@lucide/vue'
import { t } from '../../shared/i18n/language'
import { captureOwner, newCapture, saveCapture } from './captureQueue'
import { webLink } from './captureText'
import type { CaptureKind, PendingCapture } from './captureStorage'

const props = defineProps<{ textId: string; autofocus?: boolean; label?: string; disabled?: boolean; hasFiles?: boolean; saveFiles?: (text: string) => Promise<void>; ideaOnly?: boolean }>()
const body = defineModel<string>('body', { required: true })
const source = defineModel<string>('source', { default: '' })
const emit = defineEmits<{ saved: []; edit: [] }>()
const input = ref<HTMLTextAreaElement>()
const saving = ref(false)
const error = ref('')
const link = computed(() => webLink(source.value))
const filled = computed(() => !!(body.value.trim() || link.value || props.hasFiles))
const byteSize = computed(() => new TextEncoder().encode([body.value.trim(), source.value].filter(Boolean).join('\n\n')).length)
const limit = 4000
let retry: PendingCapture | undefined

function focus() { input.value?.focus({ preventScroll: true }) }
defineExpose({ focus, input })

async function save(kind: CaptureKind) {
  if (saving.value || props.disabled || !filled.value || byteSize.value > limit || kind === 'task' && props.hasFiles) return
  const owner = captureOwner.value
  if (!owner) return
  const original = body.value
  const originalSource = source.value
  const origin = document.activeElement
  const text = original.trim()
  const url = link.value?.href ?? ''
  if (!retry || retry.owner !== owner || retry.kind !== kind || retry.body !== text || retry.source !== url) {
    retry = newCapture(owner, kind, text, url)
  }
  saving.value = true
  error.value = ''
  try {
    if (props.hasFiles && props.saveFiles) await props.saveFiles(text)
    else await saveCapture(retry)
    retry = undefined
    if (body.value === original && source.value === originalSource) {
      body.value = ''
      source.value = ''
    }
    emit('saved')
  } catch (cause) {
    error.value = (cause as Error).message
  } finally {
    saving.value = false
  }
  // Keep quick capture ready for another entry without moving focus from another control.
  if (document.activeElement === document.body || document.activeElement === input.value ||
      document.activeElement === origin && origin instanceof HTMLButtonElement && origin.form === input.value?.form) {
    await nextTick(focus)
  }
}

function shortcut(event: KeyboardEvent) {
  if (event.isComposing || !(event.ctrlKey || event.metaKey)) return
  event.preventDefault()
  if (event.shiftKey && props.ideaOnly) return
  void save(event.shiftKey ? 'task' : 'idea')
}

onMounted(() => { if (props.autofocus) focus() })
</script>

<template>
  <form class="panel capture-form" @submit.prevent="save('idea')" @input="emit('edit')">
    <label v-if="label" class="capture-form-label" :for="textId">{{ label }}</label>
    <div class="idea-input-wrap">
      <textarea :id="textId" ref="input" v-model="body" :aria-label="label || t('Gedanke festhalten')"
              :aria-describedby="byteSize > limit ? textId + '-limit' : undefined"
              :placeholder="t('Was willst du dir merken?')" rows="4" maxlength="16000" @keydown.enter="shortcut"
              @keydown.esc="!$event.isComposing && input?.blur()"></textarea>
      <slot name="input-options" />
    </div>
    <div v-if="link" class="capture-source">
      <Link2 :size="16" aria-hidden="true" />
      <a :href="link.href" :title="link.href" target="_blank" rel="noopener noreferrer">{{ link.hostname }}</a>
      <button class="icon-button" type="button" :aria-label="t('Link entfernen')" :title="t('Link entfernen')" @click="source = ''; emit('edit'); focus()"><X :size="16" /></button>
    </div>
    <p v-if="byteSize > limit" :id="textId + '-limit'" class="capture-input-error" role="status">{{ t('Kürze den Text, um ihn zu speichern.') }} <span>{{ byteSize }} / {{ limit }}</span></p>
    <p v-if="error" class="capture-input-error" role="alert">{{ t(error) }}</p>
    <slot />
    <div class="capture-form-footer">
      <button class="primary action-button" :disabled="disabled || !captureOwner || !filled || byteSize > limit || saving"
              aria-keyshortcuts="Control+Enter Meta+Enter" :title="t('Strg / ⌘') + ' + Enter'"><Plus :size="17" aria-hidden="true" />{{ t('Idee speichern') }}</button>
      <button v-if="!ideaOnly" type="button" class="secondary action-button" :disabled="disabled || hasFiles || !captureOwner || !filled || byteSize > limit || saving"
              aria-keyshortcuts="Control+Shift+Enter Meta+Shift+Enter" :title="t('Als Aufgabe in die Inbox')" @click="save('task')"><ArrowRight :size="17" aria-hidden="true" />{{ t('In die Inbox') }}</button>
      <slot name="actions" />
    </div>
  </form>
</template>
