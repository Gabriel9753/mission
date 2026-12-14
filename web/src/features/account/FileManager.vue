<script setup lang="ts">
import { textFilter } from '../../shared/textFilter'
import { computed, onMounted, ref } from 'vue'
import { Download, FileText, Pencil, Trash2 } from '@lucide/vue'
import { api, usePageRead } from '../../app/session'
import { useAction } from '../../shared/planner'
import { t } from '../../shared/i18n/language'
import EditorDialog from '../../shared/ui/EditorDialog.vue'
import { fileSize, fileURL } from '../library/ideaLibrary'

type Attachment = {
  id: number; ideaId: number; name: string; mime: string; size: number; title: string
  archived: boolean; canEdit: boolean; collection: string | null
}
const files = ref<Attachment[]>([])
const query = ref('')
const largest = ref(false)
const draft = ref<Attachment>()
const deleting = ref(false)
const { busy, error, run } = useAction()
const read = usePageRead()
const total = computed(() => files.value.reduce((sum, item) => sum + item.size, 0))
const visible = computed(() => {
  const matches = textFilter(query.value)
  const rows = files.value.filter(item => matches([item.name, item.title, item.collection, item.mime].join(' ')))
  return largest.value ? rows.sort((a, b) => b.size - a.size) : rows
})
async function load() { files.value = await read<Attachment[]>('/ideas/files') ?? [] }
onMounted(() => run(load))
function edit(file: Attachment, remove: boolean) {
  deleting.value = remove
  draft.value = { ...file }
  error.value = ''
}
function save() {
  const item = draft.value
  if (!item) return
  void run(async () => {
    await api('/ideas/files', { id: item.id, delete: deleting.value, name: deleting.value ? '' : item.name.trim() })
    draft.value = undefined
    await load()
  })
}
</script>

<template>
  <section class="panel account-section">
    <h2>{{ t('Anhänge') }} · {{ files.length }} · {{ total ? fileSize(total) : '0 KB' }}</h2>
    <p class="muted hint">{{ t('Auch archivierte Ideen behalten ihre Dateien. Beim Löschen einer Idee werden ihre Anhänge automatisch entfernt.') }}</p>
    <div class="actions">
      <input v-model="query" type="search" :aria-label="t('Dateien suchen')" :placeholder="t('Dateien suchen')">
      <button class="secondary compact" :aria-pressed="largest" @click="largest = !largest">{{ t('Größte zuerst') }}</button>
    </div>
    <p v-if="error && !draft" class="notice" role="alert">{{ t(error) }} <button class="secondary" @click="run(load)">{{ t('Neu laden') }}</button></p>
    <p v-if="!busy && !error && !visible.length" class="muted hint" role="status">
      {{ t(files.length ? 'Keine passenden Einträge.' : 'Noch keine Anhänge.') }}
      <button v-if="query" class="secondary compact" @click="query = ''">{{ t('Filter zurücksetzen') }}</button>
    </p>
    <div v-for="file in visible" :key="file.id" class="file-line">
      <a :href="fileURL(file.id)" target="_blank" rel="noopener" :aria-label="file.name">
        <img v-if="file.mime.startsWith('image/')" loading="lazy" :src="fileURL(file.id)" :alt="file.name">
        <FileText v-else :size="28" />
      </a>
      <div class="file-copy">
        <a :href="fileURL(file.id)" target="_blank" rel="noopener">{{ file.name }}</a> · {{ fileSize(file.size) }}
        <RouterLink class="muted" :to="{ name: 'ideas', query: { idee: file.ideaId, archiv: file.archived ? '1' : undefined } }">
          {{ file.collection || t('Ideen-Inbox') }} · {{ file.title }} {{ file.archived ? ' · ' + t('Archiv') : '' }}
        </RouterLink>
      </div>
      <div class="actions">
        <a class="icon-button" :href="fileURL(file.id, true)" :aria-label="t('Herunterladen')" :title="t('Herunterladen')"><Download :size="16" /></a>
        <button v-if="file.canEdit" class="icon-button" :aria-label="t('Umbenennen')" :title="t('Umbenennen')" @click="edit(file, false)"><Pencil :size="16" /></button>
        <button v-if="file.canEdit" class="icon-button" :aria-label="t('Löschen')" :title="t('Löschen')" @click="edit(file, true)"><Trash2 :size="16" /></button>
      </div>
    </div>
    <EditorDialog v-if="draft" :title="t(deleting ? 'Anhang löschen?' : 'Umbenennen')" :busy="busy" :error="error"
      :submit-label="t(deleting ? 'Endgültig löschen' : 'Speichern')" @submit="save" @close="draft = undefined; error = ''">
      <p v-if="deleting">{{ draft.name }} · {{ draft.title }}</p>
      <label v-else class="field">{{ t('Dateiname mit Endung') }}<input v-model="draft.name" autofocus required maxlength="180"></label>
    </EditorDialog>
  </section>
</template>

<style scoped>
.file-line { display: flex; flex-wrap: wrap; align-items: center; gap: .75rem; border-top: 1px solid var(--line); padding-block: .6rem; }
.file-copy { flex: 1 1 11rem; min-width: 0; overflow-wrap: anywhere; font-size: .88rem; }
.file-copy .muted { display: block; font-size: .78rem; margin-top: .2rem; }
.file-line img { width: 3.2rem; height: 3.2rem; object-fit: cover; border-radius: .45rem; }
.actions { flex-wrap: wrap; }
.actions input { flex: 1 1 12rem; }
</style>
