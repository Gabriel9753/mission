<script setup lang="ts">
import { computed, nextTick, ref } from 'vue'
import { ChevronRight, Ellipsis, Folder, Pin, Plus, Users } from '@lucide/vue'
import { RouterLink } from 'vue-router'
import { api } from '../../../app/session'
import { t } from '../../../shared/i18n/language'
import { useAction } from '../../../shared/planner'
import EditorDialog from '../../../shared/ui/EditorDialog.vue'
import OptionMenu from '../../../shared/ui/OptionMenu.vue'
import type { IdeaCollection } from '../ideaLibrary'

const props = defineProps<{ collections?: IdeaCollection[] }>()
const emit = defineEmits<{ changed: []; share: [collection: IdeaCollection] }>()
const { busy, error, run } = useAction()
const title = ref('')
const description = ref('')
const nameInput = ref<HTMLInputElement>()
const editing = ref<IdeaCollection>()
const deleting = ref<IdeaCollection>()
const active = computed(() => props.collections?.filter(collection => !collection.archived) ?? [])
const archived = computed(() => props.collections?.filter(collection => collection.archived) ?? [])

function save(collection?: IdeaCollection) {
  const name = (collection?.title ?? title.value).trim()
  if (!name) return
  void run(async () => {
    await api('/ideas/collections', { action: 'save', id: collection?.id ?? 0, title: name, description: collection?.description ?? description.value })
    editing.value = undefined
    if (!collection) {
      title.value = ''
      description.value = ''
      await nextTick()
      nameInput.value?.focus()
    }
    emit('changed')
  })
}

function change(collection: IdeaCollection, action: 'pin' | 'archive' | 'delete', state = false) {
  void run(async () => {
    await api('/ideas/collections', { id: collection.id, action, state })
    deleting.value = undefined
    emit('changed')
  })
}

const collectionActions = (collection: IdeaCollection) => [
  { value: 'share', label: 'Collection freigeben' },
  { value: 'edit', label: 'Collection bearbeiten' },
  { value: 'archive', label: collection.archived ? 'Wiederherstellen' : 'Archivieren' },
  { value: 'delete', label: 'Collection löschen' },
]

function chooseAction(collection: IdeaCollection, action?: string) {
  error.value = ''
  if (action === 'share') emit('share', collection)
  if (action === 'edit') editing.value = { ...collection }
  if (action === 'archive') change(collection, 'archive', !collection.archived)
  if (action === 'delete') deleting.value = collection
}
</script>

<template>
  <section class="idea-collections">
    <form class="panel collection-composer" @submit.prevent="save()">
      <label class="sr-only" for="collection-name">{{ t('Name der Collection') }}</label>
      <input id="collection-name" ref="nameInput" v-model="title" maxlength="120" :placeholder="t('Name der Collection')" required>
      <label class="sr-only" for="collection-description">{{ t('Beschreibung (optional)') }}</label>
      <input id="collection-description" v-model="description" maxlength="400" :placeholder="t('Beschreibung (optional)')">
      <button type="submit" class="primary action-button" :disabled="busy || !title.trim()"><Plus :size="17" />{{ t('Collection erstellen') }}</button>
    </form>
    <p v-if="error && !editing && !deleting" class="notice" role="alert">{{ t(error) }}</p>
    <p v-if="!collections" class="muted" role="status">{{ t('Lädt …') }}</p>
    <p v-else-if="!collections.length" class="muted collection-empty">{{ t('Noch keine Collections.') }}</p>
    <section v-for="group in [{ label: 'Aktive Collections', rows: active }, { label: 'Archivierte Collections', rows: archived }]"
             v-show="group.rows.length" :key="group.label" class="collection-group">
      <h2>{{ t(group.label) }} <small>{{ group.rows.length }}</small></h2>
      <ul class="capture-list">
        <li v-for="collection in group.rows" :key="collection.id" class="panel collection-row">
          <RouterLink class="collection-link" :to="{ name: 'ideas', query: { collection: collection.id } }">
            <Users v-if="collection.shared" :size="19" aria-hidden="true" /><Folder v-else :size="19" aria-hidden="true" />
            <span class="collection-copy">
              <strong>{{ collection.title }}</strong>
              <span v-if="collection.description">{{ collection.description }}</span>
              <small v-if="!collection.owner">{{ t('Geteilt von') }} {{ collection.ownerName }}</small>
              <small>{{ collection.activeIdeas }} {{ t(collection.activeIdeas === 1 ? 'Idee' : 'Ideen') }}
                <template v-if="collection.archivedIdeas"> · {{ collection.archivedIdeas }} {{ t('im Archiv') }}</template>
              </small>
            </span>
            <ChevronRight class="collection-chevron" :size="16" aria-hidden="true" />
          </RouterLink>
          <div v-if="collection.owner" class="collection-actions">
            <button v-if="!collection.archived" type="button" class="icon-button" :aria-pressed="collection.pinned"
                    :title="t(collection.pinned ? 'Pin entfernen' : 'Collection anpinnen')" :aria-label="t(collection.pinned ? 'Pin entfernen' : 'Collection anpinnen')"
                    :disabled="busy" @click="change(collection, 'pin', !collection.pinned)"><Pin :size="16" /></button>
            <OptionMenu :model-value="''" :options="collectionActions(collection)" :icon="Ellipsis"
                        :label="t('Collection-Aktionen')" :title="t('Collection-Aktionen')" :disabled="busy"
                        @update:model-value="chooseAction(collection, $event)" />
          </div>
        </li>
      </ul>
    </section>
    <EditorDialog v-if="editing" :title="t('Collection bearbeiten')" :submit-label="t('Speichern')" :disabled="!editing.title.trim()"
                  :busy="busy" :error="error" @submit="save(editing)" @close="editing = undefined">
      <label class="form-field">{{ t('Name der Collection') }}<input v-model="editing.title" maxlength="120" required autofocus></label>
      <label class="form-field">{{ t('Beschreibung (optional)') }}<textarea v-model="editing.description" rows="3" maxlength="400" /></label>
    </EditorDialog>
    <EditorDialog v-if="deleting" :title="t('Collection löschen')" :submit-label="t('Collection löschen')" :busy="busy" :error="error"
                  @submit="change(deleting, 'delete')" @close="deleting = undefined">
      <p><strong>{{ deleting.title }}</strong></p>
      <p>{{ t('Die Ideen gehen an ihre Verfasser zurück. Aktive Ideen landen in deren Ideen-Inbox, archivierte Ideen bleiben im Archiv.') }}</p>
    </EditorDialog>
  </section>
</template>
