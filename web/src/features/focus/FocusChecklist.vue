<script setup lang="ts">
import { computed, nextTick, ref } from 'vue'
import { Check, ListChecks, Plus, Trash2 } from '@lucide/vue'
import { api, usePageRead } from '../../app/session'
import { t } from '../../shared/i18n/language'
import { useAction } from '../../shared/planner'
import { requestKey } from '../capture/captureQueue'
import FocusDock from './FocusDock.vue'

type Step = { id: number; title: string; done: boolean }
type Change = { action: 'add'; title: string; key: string } | { action: 'done'; stepId: number; done: boolean } | { action: 'remove'; stepId: number }
const props = defineProps<{ taskId?: number }>()
const path = '/focus/checklist'
const read = usePageRead()
const { busy, error, run } = useAction()
const steps = ref<Step[]>()
const title = ref('')
const field = ref<HTMLInputElement>()
let pendingAdd: Extract<Change, { action: 'add' }> | undefined
const done = computed(() => steps.value?.filter(step => step.done).length ?? 0)

function load() {
  if (props.taskId) void run(async () => { steps.value = await read<Step[]>(`${path}?taskId=${props.taskId}`) })
}

async function apply(change: Change) {
  steps.value = await api<Step[]>(path, { taskId: props.taskId, ...change })
}

async function restoreInput(origin: EventTarget | null) {
  await nextTick()
  const active = document.activeElement
  if ((active === document.body || active === origin) && field.value?.getClientRects().length) {
    field.value.focus({ preventScroll: true })
  }
}

function add() {
  const text = title.value.trim()
  if (!text || busy.value || !props.taskId) return
  if (pendingAdd?.title !== text) pendingAdd = { action: 'add', title: text, key: requestKey() }
  const change = pendingAdd
  const origin = document.activeElement
  void run(async () => {
    await apply(change)
    pendingAdd = undefined
    if (title.value.trim() === change.title) title.value = ''
    if (field.value?.form?.contains(origin)) await restoreInput(origin)
  })
}

function remove(step: Step, event: MouseEvent) {
  const button = event.currentTarget
  const restore = document.activeElement === button
  void run(async () => {
    await apply({ action: 'remove', stepId: step.id })
    if (restore) await restoreInput(button)
  })
}
</script>

<template>
  <FocusDock class="focus-checklist-dock" :label="t('Checkliste')" :active="!!steps?.length && done === steps.length" @open="load">
    <template #icon><ListChecks :size="17" aria-hidden="true" /></template>
    <p v-if="!taskId" class="focus-tool-empty">{{ t('Wähle eine offene Aufgabe für deine Checkliste.') }}</p>
    <template v-else>
      <p v-if="error" class="focus-checklist-error" role="alert">
        {{ t(error) }} <button type="button" class="secondary compact" :disabled="busy" @click="load">{{ t('Neu laden') }}</button>
      </p>
      <p v-if="!steps && busy" class="focus-tool-empty" role="status">{{ t('Lädt …') }}</p>
      <template v-if="steps">
        <div v-if="steps.length" class="focus-checklist-progress">
          <span role="status">{{ done }} / {{ steps.length }} {{ t('erledigt') }}</span>
          <progress :max="steps.length" :value="done" :aria-label="t('Checklisten-Fortschritt')"></progress>
        </div>
        <ul v-if="steps.length" class="focus-checklist" :aria-busy="busy">
          <li v-for="step in steps" :key="step.id" :class="{ 'checklist-done': step.done }">
            <button type="button" class="focus-checklist-step" role="checkbox" :aria-checked="step.done" :aria-disabled="busy"
                    @click="run(() => apply({ action: 'done', stepId: step.id, done: !step.done }))">
              <span class="focus-checklist-box" aria-hidden="true"><Check v-if="step.done" :size="13" /></span><span>{{ step.title }}</span>
            </button>
            <button type="button" class="icon-button focus-checklist-delete" :aria-label="t('Schritt löschen') + ' · ' + step.title" :title="t('Schritt löschen')" :aria-disabled="busy" @click="remove(step, $event)"><Trash2 :size="15" /></button>
          </li>
        </ul>
        <form class="focus-checklist-add" @submit.prevent="add">
          <input ref="field" v-model="title" type="text" maxlength="240" :placeholder="t('Schritt hinzufügen …')" :aria-label="t('Schritt hinzufügen …')">
          <button type="submit" class="secondary icon-button" :disabled="busy || !title.trim()" :title="t('Schritt hinzufügen')" :aria-label="t('Schritt hinzufügen')"><Plus :size="17" /></button>
        </form>
      </template>
    </template>
  </FocusDock>
</template>
