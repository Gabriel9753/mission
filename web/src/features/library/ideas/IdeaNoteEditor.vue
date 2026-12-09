<script setup lang="ts">
import { computed } from 'vue'
import { t } from '../../../shared/i18n/language'

defineProps<{ label: string; busy: boolean; error?: string }>()
const body = defineModel<string>({ required: true })
const emit = defineEmits<{ save: []; cancel: [] }>()
const size = computed(() => new TextEncoder().encode(body.value.trim()).length)

function shortcut(event: KeyboardEvent) {
  if (event.isComposing) return
  if (event.key === 'Enter' && (event.ctrlKey || event.metaKey)) {
    event.preventDefault()
    event.stopPropagation()
    const form = event.currentTarget as HTMLFormElement
    form.requestSubmit()
  } else if (event.key === 'Escape') {
    event.preventDefault()
    event.stopPropagation()
    emit('cancel')
  }
}
</script>

<template>
  <form class="idea-note-editor" @submit.prevent="size > 0 && size <= 1200 && !busy && emit('save')" @keydown="shortcut">
    <textarea v-model="body" rows="3" maxlength="1200" :aria-label="label" :disabled="busy"
              :placeholder="t('Was möchtest du ergänzen?')"></textarea>
    <p v-if="size > 1200" class="idea-bubble-status" role="status">{{ t('Gib eine Randnotiz mit höchstens 1.200 Bytes ein.') }}</p>
    <p v-if="error" class="idea-note-error" role="alert">{{ t(error) }} <slot name="error" /></p>
    <div class="idea-margin-actions">
      <button type="submit" class="primary compact" :disabled="busy || !size || size > 1200">{{ t('Speichern') }}</button>
      <button type="button" class="secondary compact" :disabled="busy" @click="emit('cancel')">{{ t('Abbrechen') }}</button>
    </div>
  </form>
</template>
