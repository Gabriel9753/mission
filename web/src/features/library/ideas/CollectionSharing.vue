<script setup lang="ts">
import OptionMenu from '../../../shared/ui/OptionMenu.vue'
import { computed, ref } from 'vue'
import { Eye, Trash2, Users } from '@lucide/vue'
import { api, usePageRead } from '../../../app/session'
import { t } from '../../../shared/i18n/language'
import { useAction } from '../../../shared/planner'
import EditorDialog from '../../../shared/ui/EditorDialog.vue'
import type { IdeaCollection } from '../ideaLibrary'

type Member = { username: string; displayName: string; canAdd: boolean; canEdit: boolean }
const props = defineProps<{ collection: IdeaCollection }>()
const emit = defineEmits<{ close: []; changed: [] }>()
const read = usePageRead()
const { busy, error, run } = useAction()
const members = ref<Member[]>()
const username = ref('')
const available = ref<Member[]>([])
const options = computed(() => available.value.map(user => ({
  value: user.username, literal: true,
  label: user.displayName ? user.displayName + ' · @' + user.username : '@' + user.username,
})))
const canAdd = ref(false)
const canEdit = ref(false)
const endpoint = '/ideas/collections/members'

async function load() {
  const path = endpoint + '?id=' + props.collection.id
  const [current, candidates] = await Promise.all([read<Member[]>(path), read<Member[]>(path + '&available=1')])
  members.value = current ?? []
  available.value = candidates ?? []
}
void run(load)

function save(member?: Member, remove = false) {
  const name = member?.username ?? username.value.trim()
  if (!name) return
  void run(async () => {
    await api(endpoint, {
      collectionId: props.collection.id, username: name, remove,
      canAdd: member?.canAdd ?? canAdd.value, canEdit: member?.canEdit ?? canEdit.value,
    })
    if (!member) {
      username.value = ''
      canAdd.value = false
      canEdit.value = false
    }
    emit('changed')
    await load()
  })
}

function change(member: Member, permission: 'canAdd' | 'canEdit', event: Event) {
  const checkbox = event.target as HTMLInputElement
  const next = checkbox.checked
  checkbox.checked = member[permission]
  save({ ...member, [permission]: next })
}
</script>

<template>
  <EditorDialog class="collection-share-dialog" :title="t('Collection freigeben')" :submit-label="t('Freigeben')"
                :busy="busy" :error="error" :disabled="!username.trim()" @close="emit('close')" @submit="save()">
    <p class="collection-share-title"><Users :size="17" />{{ collection.title }}</p>
    <div class="collection-share-add">
      <label class="field">{{ t('Benutzername') }}
        <OptionMenu v-model="username" :label="t('Benutzername')" :options="options" searchable
          :placeholder="t('Person auswählen')" :disabled="busy" />
      </label>
      <div class="collection-permissions">
        <span><Eye :size="15" />{{ t('Lesen') }}</span>
        <label><input v-model="canAdd" type="checkbox" :disabled="busy">{{ t('Hinzufügen') }}</label>
        <label><input v-model="canEdit" type="checkbox" :disabled="busy">{{ t('Bearbeiten') }}</label>
      </div>
    </div>
    <section class="collection-share-members">
      <h3>{{ t('Personen mit Zugriff') }}</h3>
      <p v-if="members && !members.length" class="muted hint">{{ t('Noch keine Freigaben.') }}</p>
      <ul v-if="members?.length">
        <li v-for="member in members" :key="member.username" class="collection-share-member">
          <div class="collection-member-name">
            <strong>{{ member.displayName || member.username }}</strong>
            <small v-if="member.displayName" class="muted">@{{ member.username }}</small>
          </div>
          <div class="collection-permissions">
            <span><Eye :size="15" />{{ t('Lesen') }}</span>
            <label><input type="checkbox" :aria-label="t('Hinzufügen') + ' · ' + member.username" :checked="member.canAdd"
                          :disabled="busy" @change="change(member, 'canAdd', $event)">{{ t('Hinzufügen') }}</label>
            <label><input type="checkbox" :aria-label="t('Bearbeiten') + ' · ' + member.username" :checked="member.canEdit"
                          :disabled="busy" @change="change(member, 'canEdit', $event)">{{ t('Bearbeiten') }}</label>
          </div>
          <button type="button" class="icon-button idea-trash" :aria-label="t('Zugriff entfernen') + ' · ' + member.username"
                  :title="t('Zugriff entfernen')" :disabled="busy" @click="save(member, true)"><Trash2 :size="16" /></button>
        </li>
      </ul>
    </section>
  </EditorDialog>
</template>

<style scoped>
.collection-share-dialog { max-width: 39rem; }
.collection-share-title { display: flex; align-items: center; gap: .55rem; font-size: .9rem; color: var(--muted); overflow-wrap: anywhere; }
.collection-share-title svg { flex: none; }
.collection-share-add { display: grid; gap: .65rem; }
.collection-permissions { display: flex; flex-wrap: wrap; align-items: center; gap: .35rem .75rem; }
.collection-permissions > :is(span, label) { display: inline-flex; align-items: center; gap: .3rem; font-size: .78rem; min-height: 1.8rem; }
.collection-permissions > span { color: var(--muted); }
.collection-permissions input { margin: 0; min-height: initial; flex: none; accent-color: var(--accent); }
.collection-share-members { border-top: 1px solid var(--line); padding-block-start: .7rem; }
.collection-share-members h3 { margin: 0 0 .45rem; font-size: .86rem; }
.collection-share-members ul { list-style: none; margin: 0; padding: 0; }
.collection-share-member { display: grid; grid-template-columns: minmax(0, 1fr) auto auto; align-items: center; gap: .45rem; padding: .45rem 0; }
.collection-share-member + li { border-top: 1px solid var(--line); }
.collection-member-name { display: grid; gap: .1rem; font-size: .83rem; overflow-wrap: anywhere; }
@media (max-width: 35rem) {
  .collection-share-member { grid-template-columns: minmax(0, 1fr) auto; gap: .2rem .4rem; }
  .collection-share-member .collection-permissions { grid-row: 2; grid-column: 1 / -1; }
  .collection-share-member .icon-button { grid-column: 2; grid-row: 1; }
}
</style>
