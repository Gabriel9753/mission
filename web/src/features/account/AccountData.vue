<script setup lang="ts">
import { t } from '../../shared/i18n/language'
import { ref } from 'vue'
import { Download, Trash2, Upload } from '@lucide/vue'
import { api } from '../../app/session'
import { useAction } from '../../shared/planner'

const file = ref<File>()
const fileInput = ref<HTMLInputElement>()
const confirmation = ref('')
const clearDialog = ref<HTMLDialogElement>()
const status = ref('')
const { busy, error, run } = useAction()

function download(format: 'json' | 'csv') {
  void run(async () => {
    status.value = ''
    const data = await api<{ csv?: string }>('/account/data?format=' + format)
    const content = format === 'csv' ? '\ufeff' + data.csv : JSON.stringify(data, null, 2)
    const blob = new Blob([content], { type: format === 'csv' ? 'text/csv;charset=utf-8' : 'application/json;charset=utf-8' })
    const url = URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.download = `mission-${new Date().toISOString().slice(0, 10)}.${format}`
    link.href = url
    link.click()
    setTimeout(() => URL.revokeObjectURL(url), 1000)
  })
}

function importFile() {
  const selected = file.value
  if (!selected) return
  void run(async () => {
    status.value = ''
    const format = selected.name.split('.').pop()?.toLowerCase()
    if (!['csv', 'json'].includes(format ?? '') || selected.size > 64 * 1024 * 1024) {
      throw new Error('Wähle eine JSON- oder CSV-Datei mit höchstens 64 MB.')
    }
    const result = await api<{ duplicate: boolean; tasks: number; goals: number; entries: number; skippedTimes: number }>(
      '/account/import', { format, data: await selected.text() }, undefined, 61_000,
    )
    status.value = result.duplicate
      ? t('Diese Datei wurde bereits importiert.')
      : [t('Import abgeschlossen.'), result.tasks + ' ' + t('Aufgaben'), result.goals + ' ' + t('Ziele'), result.entries + ' ' + t('Buchungen'),
        ...(result.skippedTimes ? [result.skippedTimes + ' ' + t('Zeitüberschneidungen übersprungen')] : [])].join(' · ')
    file.value = undefined
    if (fileInput.value) fileInput.value.value = ''
  })
}

function openClear() {
  confirmation.value = ''
  error.value = ''
  status.value = ''
  clearDialog.value?.showModal()
}

function closeClear() {
  if (!busy.value) {
    clearDialog.value?.close()
    error.value = ''
  }
}

function clearTasks() {
  void run(async () => {
    const result = await api<{ count: number }>('/account/tasks/clear', { confirmation: confirmation.value })
    clearDialog.value?.close()
    status.value = result.count === 1 ? t('Eine Aufgabe gelöscht.') : result.count + ' ' + t('Aufgaben gelöscht.')
  })
}
</script>

<template>
  <section class="panel account-data" :aria-label="t('Daten verwalten')">
    <h2>{{ t('Daten verwalten') }}</h2>
    <div class="data-section">
      <div><h3>Export</h3><p class="muted">{{ t('JSON enthält persönliche Aufgaben, Ziele, Serien, Ideen, Buchungen und Reflexionen. CSV enthält persönliche Aufgaben für die Tabellenbearbeitung.') }}</p></div>
      <div class="actions">
        <button class="secondary action-button" :disabled="busy" @click="download('json')"><Download :size="16" /> {{ t('JSON exportieren') }}</button>
        <button class="secondary action-button" :disabled="busy" @click="download('csv')"><Download :size="16" /> {{ t('CSV exportieren') }}</button>
      </div>
    </div>
    <form class="data-section" @submit.prevent="importFile">
      <div><h3>Import</h3><p class="muted">{{ t('Der Import fügt persönliche Daten hinzu. Vorhandene Reflexionen und überlappende Zeitbuchungen haben Vorrang.') }}</p></div>
      <label class="field">{{ t('Datei auswählen') }}<input ref="fileInput" type="file" accept=".json,.csv" @change="file = ($event.target as HTMLInputElement).files?.[0]"></label>
      <button class="secondary action-button" :disabled="!file || busy"><Upload :size="16" /> {{ t('Importieren') }}</button>
    </form>
    <div class="data-section data-danger">
      <div><h3>{{ t('Persönliche Aufgaben löschen') }}</h3><p class="muted">{{ t('Entfernt persönliche Aufgaben und beendet ihre Serien. Ziele, Teamaufgaben, Buchungen und Reflexionen bleiben erhalten.') }}</p></div>
      <button class="secondary delete-link action-button" :disabled="busy" @click="openClear"><Trash2 :size="16" /> {{ t('Alle persönlichen Aufgaben löschen') }}</button>
    </div>
    <p v-if="status" class="inline-feedback" role="status">{{ status }}</p>
    <p v-if="error && !clearDialog?.open" class="notice" role="alert">{{ t(error) }}</p>
    <dialog ref="clearDialog" class="task-settings panel settings-confirm" aria-labelledby="clear-title" @cancel.prevent="closeClear">
      <form class="settings-layout" @submit.prevent="clearTasks">
        <header class="settings-header"><h2 id="clear-title">{{ t('Alle persönlichen Aufgaben löschen?') }}</h2></header>
        <div class="settings-body">
          <p class="muted">{{ t('Die Aufgaben verschwinden aus Inbox und Plan. Bereits erfasste Zeiten bleiben im Logbuch.') }}</p>
          <label class="field">{{ t('Tippe LÖSCHEN zur Bestätigung') }}<input v-model="confirmation" required autocomplete="off" autofocus></label>
          <p v-if="error" class="notice" role="alert">{{ t(error) }}</p>
        </div>
        <footer class="settings-footer">
          <button type="button" class="secondary" :disabled="busy" @click="closeClear">{{ t('Abbrechen') }}</button>
          <button class="danger-button" :disabled="busy || confirmation !== 'LÖSCHEN'">{{ t('Aufgaben löschen') }}</button>
        </footer>
      </form>
    </dialog>
  </section>
</template>
