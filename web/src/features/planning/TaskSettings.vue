<script setup lang="ts">
import { t } from '../../shared/i18n/language'
import { nextTick, onBeforeUnmount, onMounted, ref, useId } from 'vue'
import { Plus, Trash2, X } from '@lucide/vue'
import NoteEditor from './NoteEditor.vue'
import TaskTitleInput from './TaskTitleInput.vue'
import { timestamp } from '../../shared/planner'

const props = defineProps<{
  existing: boolean
  completed: boolean
  recurring?: boolean
  deletable?: boolean
  confirmOnOpen?: boolean
  busy: boolean
  error: string
  createdAt?: string | null
}>()
const title = defineModel<string>('title', { required: true })
const notes = defineModel<string>('notes', { required: true })
const emit = defineEmits<{ save: []; close: []; delete: [] }>()
const dialog = ref<HTMLDialogElement>()
const headingID = useId()
const titleInput = ref<InstanceType<typeof TaskTitleInput>>()
const cancelDelete = ref<HTMLButtonElement>()
const deleting = ref(Boolean(props.confirmOnOpen && props.deletable))

function close() {
  if (props.busy) return
  if (deleting.value) {
    if (props.confirmOnOpen) {
      emit('close')
      return
    }
    deleting.value = false
    void nextTick(() => titleInput.value?.focus())
    return
  }
  emit('close')
}

function askToDelete() {
  deleting.value = true
  void nextTick(() => cancelDelete.value?.focus())
}

function revealInvalid(event: Event) {
  const target = event.target
  if (target instanceof HTMLElement) target.closest('details')?.setAttribute('open', '')
}

function saveShortcut(event: KeyboardEvent) {
  if (!(event.ctrlKey || event.metaKey) || props.busy || deleting.value) return
  event.preventDefault()
  dialog.value?.querySelector('form')?.requestSubmit()
}

onMounted(() => dialog.value?.showModal())
onBeforeUnmount(() => dialog.value?.close())
</script>

<template>
  <dialog ref="dialog" class="task-settings panel" :class="{ 'settings-confirm': deleting }" :aria-labelledby="headingID" @cancel.prevent="close" @keydown.enter="saveShortcut">
    <div v-if="deleting" class="settings-layout">
      <header class="settings-header">
        <h2 :id="headingID">{{ recurring ? t('Termin löschen?') : t('Aufgabe löschen?') }}</h2>
        <button type="button" class="icon-button" :aria-label="confirmOnOpen ? t('Schließen') : t('Zurück zu den Einstellungen')" :disabled="busy" @click="close"><X :size="19" /></button>
      </header>
      <div class="settings-body">
        <p class="settings-delete-title">{{ title }}</p>
        <p class="muted">{{ t('Bereits erfasste Zeiten bleiben im Logbuch.') }}<template v-if="recurring"> {{ t('Weitere Termine der Serie bleiben bestehen.') }}</template></p>
        <p v-if="error" class="notice" role="alert">{{ t(error) }}</p>
      </div>
      <footer class="settings-footer">
        <button ref="cancelDelete" type="button" class="secondary" autofocus :disabled="busy" @click="close">{{ t('Abbrechen') }}</button>
        <button type="button" class="danger-button action-button" :disabled="busy" @click="emit('delete')"><Trash2 :size="16" /> {{ recurring ? t('Termin löschen') : t('Aufgabe löschen') }}</button>
      </footer>
    </div>
    <form v-else class="settings-layout" @submit.prevent="emit('save')" @invalid.capture="revealInvalid">
      <header class="settings-header">
        <div class="settings-heading">
          <h2 :id="headingID">{{ existing ? t('Aufgabeneinstellungen') : t('Neue Aufgabe') }}</h2>
          <span v-if="existing" class="settings-status">{{ completed ? t('Erledigt') : t('Offen') }}</span>
        </div>
        <button type="button" class="icon-button" :aria-label="t('Schließen')" :disabled="busy" @click="close"><X :size="19" /></button>
      </header>
      <div class="settings-body">
        <p v-if="error" class="notice" role="alert">{{ t(error) }}</p>
        <label class="field settings-title">{{ t('Titel') }}<TaskTitleInput ref="titleInput" v-model="title" :plain="existing" required autofocus /></label>
        <slot></slot>
        <NoteEditor v-model="notes" />
        <small v-if="createdAt" class="muted task-timestamp">{{ t('Erstellt am') }} <time :datetime="createdAt">{{ timestamp(createdAt) }}</time></small>
      </div>
      <footer class="settings-footer">
        <button v-if="deletable" type="button" class="delete-link action-button" :disabled="busy" @click="askToDelete"><Trash2 :size="16" /> {{ t('Löschen') }}</button>
        <button type="button" class="secondary" :disabled="busy" @click="close">{{ t('Abbrechen') }}</button>
        <button type="submit" class="primary action-button" :disabled="busy"><Plus v-if="!existing" :size="17" />{{ existing ? t('Speichern') : t('Aufgabe erstellen') }}</button>
      </footer>
    </form>
  </dialog>
</template>
