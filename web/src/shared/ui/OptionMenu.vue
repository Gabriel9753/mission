<script setup lang="ts" generic="T extends string | number | null">
import { computed, nextTick, onMounted, onUnmounted, ref, useId, watch, type Component } from 'vue'
import { Check, ChevronDown } from '@lucide/vue'
import { textFilter } from '../textFilter'
import { t } from '../i18n/language'

const props = defineProps<{
  label: string
  options: ReadonlyArray<{ value: T; label: string; disabled?: boolean; group?: string; color?: string; literal?: boolean }>
  icon?: Component
  palette?: boolean
  disabled?: boolean
  autofocus?: boolean
  editable?: boolean
  searchable?: boolean
  placeholder?: string
  maxlength?: number
  required?: boolean
}>()
const model = defineModel<T>()
const input = defineModel<string>('text')
const emit = defineEmits<{ change: [] }>()
const root = ref<HTMLElement>()
const trigger = ref<HTMLButtonElement | HTMLInputElement>()
const popup = ref<HTMLUListElement>()
const open = ref(false)
const filtering = ref(false)
const search = ref('')
const active = ref(-1)
const id = useId()
function display(option: { label: string; literal?: boolean }) { return option.literal ? option.label : t(option.label) }
const options = computed(() => {
  const term = filtering.value ? (props.editable ? input.value : search.value)?.trim() : ''
  if (!term) return props.options
  const matches = textFilter(term)
  return props.options.filter(option => matches(display(option)) || (option.value != null && matches(String(option.value))))
})
const value = computed(() => props.editable ? input.value : model.value)
const selected = computed(() => props.options.find(option => option.value === value.value))
const fieldValue = computed({
  get: () => props.editable ? input.value ?? '' : filtering.value ? search.value : selected.value ? display(selected.value) : '',
  set: (text: string) => {
    if (props.editable) input.value = text
    else search.value = text
    filtering.value = true
    active.value = props.searchable ? options.value.findIndex(option => !option.disabled) : -1
    open.value = true
  },
})
const listOpen = computed(() => open.value && (!!options.value.length || !!props.searchable) && !props.disabled)

function position() {
  const bounds = trigger.value?.getBoundingClientRect()
  const menu = popup.value
  if (!bounds || !menu) return
  const width = document.documentElement.clientWidth
  const height = document.documentElement.clientHeight
  if (bounds.bottom <= 0 || bounds.top >= height) {
    close()
    return
  }
  const below = height - bounds.bottom - 12
  const above = bounds.top - 12
  const up = below < 180 && above > below
  menu.style.maxHeight = Math.max(0, Math.min(300, up ? above : below)) + 'px'
  menu.style.minWidth = Math.max(0, Math.min(width - 16, Math.max(176, bounds.width))) + 'px'
  menu.style.left = Math.max(8, Math.min(bounds.left, width - menu.offsetWidth - 8)) + 'px'
  menu.style.top = (up ? bounds.top - menu.offsetHeight - 5 : bounds.bottom + 5) + 'px'
}

function revealActive() {
  const menu = popup.value
  const item = menu?.querySelector<HTMLElement>('[data-active]')
  if (!menu || !item) return
  const bounds = menu.getBoundingClientRect()
  const row = item.getBoundingClientRect()
  if (row.top < bounds.top) menu.scrollTop -= bounds.top - row.top + 4
  if (row.bottom > bounds.bottom) menu.scrollTop += row.bottom - bounds.bottom + 4
}

function show() {
  if (props.disabled) return
  const current = options.value.findIndex(option => option.value === value.value && !option.disabled)
  active.value = current < 0 && !props.editable ? options.value.findIndex(option => !option.disabled) : current
  open.value = true
}

function close() {
  open.value = false
  filtering.value = false
  search.value = ''
  popup.value?.hidePopover?.()
}

function choose(index: number) {
  const option = options.value[index]
  if (!option || option.disabled) return
  const changed = option.value !== value.value
  if (props.editable && typeof option.value === 'string') input.value = option.value
  else model.value = option.value
  close()
  if (changed) emit('change')
}

function step(direction: number, from = active.value) {
  for (let index = from + direction; index >= 0 && index < options.value.length; index += direction) {
    if (options.value[index]?.disabled) continue
    active.value = index
    return
  }
}

function key(event: KeyboardEvent) {
  if (event.ctrlKey || event.metaKey || event.altKey || event.isComposing) return
  if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
    if (!options.value.length) return
    event.preventDefault()
    const direction = event.key === 'ArrowDown' ? 1 : -1
    if (!listOpen.value) {
      filtering.value = false
      show()
    } else step(direction, direction < 0 && active.value < 0 ? options.value.length : active.value)
    return
  }
  if (!listOpen.value) return
  if (event.key === 'Escape') {
    event.preventDefault()
    event.stopPropagation()
    close()
  } else if ((event.key === 'Enter' && (active.value >= 0 || props.searchable)) || (!props.editable && !props.searchable && event.key === ' ')) {
    event.preventDefault()
    choose(active.value)
  } else if (event.key === 'Tab') close()
  else if (!props.editable && !props.searchable) {
    if (event.key === 'Home' || event.key === 'End') {
      event.preventDefault()
      if (event.key === 'Home') step(1, -1)
      else step(-1, options.value.length)
    } else if (event.key.length === 1) {
      const letter = event.key.toLocaleLowerCase()
      for (let offset = 1; offset <= options.value.length; offset++) {
        const index = (active.value + offset) % options.value.length
        const option = options.value[index]
        if (!option || option.disabled || !display(option).toLocaleLowerCase().startsWith(letter)) continue
        event.preventDefault()
        active.value = index
        break
      }
    }
  }
}

function selectField(event: FocusEvent) {
  if (props.searchable) (event.target as HTMLInputElement).select()
}

function outside(event: PointerEvent) {
  const target = event.target
  if (target instanceof Node && !root.value?.contains(target)) close()
}

// A searchable picker can receive its choices after the user has already typed.
watch(options, rows => {
  if (!open.value || !props.searchable) return
  const current = rows[active.value]
  if (!current || current.disabled) active.value = rows.findIndex(row => !row.disabled)
})
watch([listOpen, options], async () => {
  await nextTick()
  if (!listOpen.value || !popup.value) return
  if (popup.value.showPopover && !popup.value.matches(':popover-open')) popup.value.showPopover()
  position()
  revealActive()
})
watch(active, () => { if (listOpen.value) void nextTick(revealActive) })
watch(listOpen, (visible, _, cleanup) => {
  if (!visible) return
  document.addEventListener('pointerdown', outside)
  window.addEventListener('resize', position)
  window.addEventListener('scroll', position, true)
  cleanup(() => {
    document.removeEventListener('pointerdown', outside)
    window.removeEventListener('resize', position)
    window.removeEventListener('scroll', position, true)
  })
})
onMounted(() => {
  if (props.autofocus && !props.disabled) trigger.value?.focus({ preventScroll: true })
})
onUnmounted(close)
</script>

<template>
  <div ref="root" class="option-menu" :class="{ 'option-menu-editable': editable || searchable, 'option-menu-searchable': searchable, 'option-menu-palette': palette }">
    <input v-if="editable || searchable" ref="trigger" v-model="fieldValue" role="combobox" :aria-label="label" :aria-expanded="listOpen"
           :aria-controls="listOpen ? id : undefined" :aria-activedescendant="listOpen && active >= 0 ? id + '-' + active : undefined"
           aria-autocomplete="list" autocomplete="off" autocapitalize="none" :placeholder="placeholder" :maxlength="maxlength"
           :required="required" :disabled="disabled" :autofocus="autofocus" @focus="selectField" @click="!open && show()" @keydown="key" @blur="close">
    <button v-else ref="trigger" class="option-trigger" type="button" role="combobox" :aria-label="selected ? label + ' · ' + display(selected) : label"
            :autofocus="autofocus" :disabled="disabled" :class="palette && selected?.color ? 'goal-' + selected.color : undefined"
            :aria-expanded="listOpen" :aria-controls="listOpen ? id : undefined" :aria-activedescendant="listOpen && active >= 0 ? id + '-' + active : undefined"
            @click="open ? close() : show()" @keydown="key" @blur="close">
      <component :is="icon" v-if="icon" :size="14" aria-hidden="true" />
      <i v-if="selected?.color" class="option-swatch" :class="'goal-' + selected.color" aria-hidden="true"></i>
      <span>{{ selected ? display(selected) : placeholder || label }}</span><ChevronDown :size="13" aria-hidden="true" />
    </button>
    <ul v-if="listOpen" :id="id" ref="popup" popover="manual" class="option-popup" role="listbox" :aria-label="label">
      <li v-if="!options.length" class="option-group" role="presentation">{{ t('Keine Treffer') }}</li>
      <template v-for="(option, index) in options" :key="option.value ?? 'none'">
        <li v-if="option.group && option.group !== options[index - 1]?.group" class="option-group" role="presentation">{{ t(option.group) }}</li>
        <li :id="id + '-' + index" role="option" :aria-selected="value === option.value" :aria-disabled="option.disabled || undefined"
            :class="palette && option.color ? 'goal-' + option.color : undefined"
            :data-active="index === active ? '' : undefined" @pointermove="!option.disabled && (active = index)" @mousedown.prevent @click="choose(index)">
          <i v-if="option.color" class="option-swatch" :class="'goal-' + option.color" aria-hidden="true"></i>
          <span>{{ display(option) }}</span><Check v-if="value === option.value" :size="14" aria-hidden="true" />
        </li>
      </template>
    </ul>
  </div>
</template>
