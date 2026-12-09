<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, useId } from 'vue'
import { X } from '@lucide/vue'
import { t } from '../i18n/language'

const props = defineProps<{ title: string; busy?: boolean; error?: string; submitLabel?: string; disabled?: boolean }>()
const emit = defineEmits<{ close: []; submit: [] }>()
const dialog = ref<HTMLDialogElement>()
const heading = useId()

function close() { if (!props.busy) emit('close') }
function submit() { if (props.submitLabel && !props.disabled && !props.busy) emit('submit') }
function shortcut(event: KeyboardEvent) {
  if (props.submitLabel && !event.isComposing && (event.ctrlKey || event.metaKey)) {
    event.preventDefault()
    dialog.value?.querySelector('form')?.requestSubmit()
  }
}

onMounted(() => dialog.value?.showModal())
onBeforeUnmount(() => dialog.value?.close())
</script>

<template>
  <dialog ref="dialog" class="panel task-settings editor-dialog" :aria-labelledby="heading" @cancel.prevent="close">
    <form class="settings-layout" @submit.prevent="submit" @keydown.enter="shortcut">
      <header class="settings-header">
        <h2 :id="heading">{{ title }}</h2>
        <button type="button" class="icon-button" :aria-label="t('Schließen')" :disabled="busy" @click="close"><X :size="19" /></button>
      </header>
      <div class="settings-body">
        <p v-if="error" class="notice" role="alert">{{ t(error) }}</p>
        <slot />
      </div>
      <footer v-if="submitLabel" class="settings-footer">
        <slot name="secondary" />
        <button type="button" class="secondary" :disabled="busy" @click="close">{{ t('Abbrechen') }}</button>
        <button type="submit" class="primary" :disabled="busy || disabled">{{ submitLabel }}</button>
      </footer>
    </form>
  </dialog>
</template>
