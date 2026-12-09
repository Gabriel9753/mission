<script setup lang="ts">
import { t } from '../../shared/i18n/language'
import { computed, onMounted, ref, useId, watch } from 'vue'
import { suggestTaskTitles, warmTaskSuggestions } from './taskSuggestions'

defineOptions({ inheritAttrs: false })
const props = defineProps<{ plain?: boolean }>()
const model = defineModel<string>({ default: '' })
const input = ref<HTMLInputElement>()
const id = useId()
const focused = ref(false)
const dismissed = ref(false)
const selection = ref(-1)
const matches = computed(() => focused.value && !dismissed.value && !props.plain ? suggestTaskTitles(model.value) : [])
watch(model, () => { selection.value = -1 })
onMounted(() => { if (!props.plain) warmTaskSuggestions() })
defineExpose({ focus: () => input.value?.focus() })

function choose(index: number) {
  const match = matches.value[index]
  if (!match) return
  model.value = match.title
  dismissed.value = true
  selection.value = -1
}

function key(event: KeyboardEvent) {
  if (!matches.value.length || event.ctrlKey || event.metaKey || event.isComposing) return
  switch (event.key) {
    case 'ArrowDown':
    case 'ArrowUp':
      event.preventDefault()
      selection.value = event.key === 'ArrowDown' ? Math.min(selection.value + 1, matches.value.length - 1)
        : selection.value <= 0 ? matches.value.length - 1 : selection.value - 1
      break
    case 'Escape':
      event.preventDefault()
      event.stopPropagation()
      dismissed.value = true
      break
    case 'Enter':
      if (selection.value < 0) return
      event.preventDefault()
      choose(selection.value)
  }
}
</script>

<template>
  <span class="title-completer">
    <input v-bind="$attrs" ref="input" v-model="model" maxlength="240" autocomplete="off"
           :role="plain ? undefined : 'combobox'" :aria-autocomplete="plain ? undefined : 'list'"
           :aria-expanded="plain ? undefined : !!matches.length" :aria-controls="matches.length ? id : undefined"
           :aria-activedescendant="matches[selection] ? id + '-' + selection : undefined"
           @input="dismissed = false" @focus="focused = true; warmTaskSuggestions()" @blur="focused = false; selection = -1" @keydown="key">
    <span v-if="matches.length" :id="id" class="title-suggestions" role="listbox" :aria-label="t('Ähnliche Aufgaben')">
      <span v-for="(match, index) in matches" :id="id + '-' + index" :key="match.title" role="option"
            :aria-selected="selection === index" @pointerdown.prevent @click="choose(index)">
        <span>{{ match.title }}</span><small v-if="match.count > 1">{{ match.count }}×</small>
      </span>
    </span>
  </span>
</template>

<style scoped>
.title-completer { position: relative; display: block; flex: 1; min-width: 0; }
.title-completer input { width: 100%; }
.title-suggestions { position: absolute; z-index: 6; min-width: max(100%, min(11rem, 65vw)); max-width: min(21rem, 78vw); inset-block-start: 100%; inset-inline-start: 0; display: grid; gap: .1rem; padding: .24rem; border: 1px solid var(--line); border-radius: .55rem; background: var(--surface-raised); box-shadow: 0 .5rem 1.7rem #0004; text-transform: none; font-weight: 450; letter-spacing: normal; }
[role=option] { display: flex; gap: .6rem; justify-content: space-between; align-items: center; padding: .43rem .48rem; border-radius: .3rem; cursor: pointer; font-size: .78rem; }
[role=option] > span { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
[role=option]:hover, [role=option][aria-selected=true] { background: var(--surface); color: var(--accent); }
small { color: var(--muted); }
</style>
