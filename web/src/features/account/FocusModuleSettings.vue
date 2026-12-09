<script setup lang="ts">
import { nextTick, ref } from 'vue'
import { ArrowDown, ArrowUp } from '@lucide/vue'
import { focusModuleOptions, type FocusModulePreference } from '../../shared/focusModules'
import { t } from '../../shared/i18n/language'

defineProps<{ busy: boolean }>()
const modules = defineModel<FocusModulePreference[]>({ required: true })
const list = ref<HTMLOListElement>()

async function move(index: number, direction: -1 | 1, event: MouseEvent) {
  const next = index + direction
  if (next < 0 || next >= modules.value.length) return
  const origin = event.currentTarget
  const restore = document.activeElement === origin
  const order = [...modules.value]
  const [module] = order.splice(index, 1)
  if (!module) return
  order.splice(next, 0, module)
  modules.value = order
  if (!restore) return
  await nextTick()
  const row = list.value?.children[next]
  const button = row?.querySelector<HTMLButtonElement>(`button[data-direction="${direction}"]:not(:disabled)`)
    ?? row?.querySelector<HTMLButtonElement>('button:not(:disabled)')
  button?.focus({ preventScroll: true })
}
</script>

<template>
  <fieldset class="preference-group focus-module-settings">
    <legend>{{ t('Fokusmodule') }}</legend>
    <p class="muted hint">{{ t('Wähle die sichtbaren Module und ihre Reihenfolge.') }}</p>
    <ol ref="list" class="focus-module-list">
      <li v-for="(module, index) in modules" :key="module.id">
        <label class="focus-module-choice" :class="{ 'focus-module-hidden': !module.visible }">
          <input v-model="module.visible" type="checkbox" :disabled="busy">
          <component :is="focusModuleOptions[module.id].icon" :size="17" aria-hidden="true" />
          <span>{{ t(focusModuleOptions[module.id].label) }}</span>
        </label>
        <div class="focus-module-move">
          <button type="button" class="icon-button" data-direction="-1" :disabled="busy || index === 0"
                  :aria-label="t(focusModuleOptions[module.id].label) + ' · ' + t('Nach oben verschieben')" :title="t('Nach oben verschieben')" @click="move(index, -1, $event)"><ArrowUp :size="16" /></button>
          <button type="button" class="icon-button" data-direction="1" :disabled="busy || index === modules.length - 1"
                  :aria-label="t(focusModuleOptions[module.id].label) + ' · ' + t('Nach unten verschieben')" :title="t('Nach unten verschieben')" @click="move(index, 1, $event)"><ArrowDown :size="16" /></button>
        </div>
      </li>
    </ol>
  </fieldset>
</template>
