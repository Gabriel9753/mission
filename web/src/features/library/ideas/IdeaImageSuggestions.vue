<script setup lang="ts">
import { computed, nextTick, ref, useId, watch } from 'vue'
import { Image as ImageIcon } from '@lucide/vue'
import { ideaImageNameKey } from './ideaMarkdown'
import { ideaImageReference } from './ideaImageNames'
import { t } from '../../../shared/i18n/language'

const props = defineProps<{ field?: HTMLTextAreaElement; names: string[]; disabled?: boolean }>()
const body = defineModel<string>({ required: true })
const anchor = ref<{ start: number; end: number; query: string; tag: string }>()
const active = ref(0)
const id = useId()
let dismissed = ''
let composing = false

const matches = computed(() => {
  const current = anchor.value
  if (!current || props.disabled) return []
  const query = ideaImageNameKey(current.query)
  const taken = new Set<string>()
  return props.names.filter(name => {
    const key = ideaImageNameKey(name)
    if (taken.has(key)) return false
    taken.add(key)
    return true
  }).map(name => ({ name, index: ideaImageNameKey(name).indexOf(query) }))
    .filter(match => match.index !== -1)
    .sort((a, b) => a.index - b.index)
    .map(match => match.name)
})

function refresh() {
  const field = props.field
  const cursor = field?.selectionStart ?? 0
  if (!field || props.disabled || composing || document.activeElement !== field || field.selectionEnd !== cursor) {
    anchor.value = undefined
    return
  }
  // An attachment name fits in 180 bytes, plus escaped brackets and delimiters.
  const start = Math.max(0, cursor - 368)
  const before = field.value.slice(start, cursor)
  const match = /(?<![\\\[])\[\[((?:\\[\\\[\]]|[^\\\[\]\r\n])*)$/.exec(before)
  if (!match) {
    dismissed = ''
    anchor.value = undefined
    return
  }
  const offset = start + match.index
  const tag = offset + ':' + match[0]
  if (dismissed === tag) return
  dismissed = ''
  if (tag !== anchor.value?.tag) active.value = 0
  const remaining = /^(?:\\[\\\[\]]|[^\\\[\]\r\n])*\]\]/.exec(field.value.slice(cursor, cursor + 368))
  anchor.value = { start: offset, end: cursor + (remaining?.[0].length ?? 0), query: match[1]!.replace(/\\([\\\[\]])/g, '$1'), tag }
}

function choose(name: string) {
  const field = props.field
  const current = anchor.value
  if (!field || !current) return
  const reference = ideaImageReference(name)
  body.value = field.value.slice(0, current.start) + reference + field.value.slice(current.end)
  anchor.value = undefined
  void nextTick(() => {
    field.focus({ preventScroll: true })
    field.setSelectionRange(current.start + reference.length, current.start + reference.length)
  })
}

function key(event: KeyboardEvent) {
  const count = matches.value.length
  if (!count || event.ctrlKey || event.metaKey || event.altKey || event.isComposing || event.shiftKey && event.key === 'Tab') return
  switch (event.key) {
    case 'ArrowDown': active.value = (active.value + 1) % count; break
    case 'ArrowUp': active.value = (active.value + count - 1) % count; break
    case 'Escape': dismissed = anchor.value?.tag ?? ''; anchor.value = undefined; break
    case 'Enter':
    case 'Tab': choose(matches.value[active.value] ?? matches.value[0]!); break
    default: return
  }
  event.preventDefault()
  event.stopImmediatePropagation()
}

function blur() { anchor.value = undefined }
function compositionStart() { composing = true; blur() }
function compositionEnd() { composing = false; refresh() }

watch(() => props.field, (field, _, cleanup) => {
  if (!field) return
  const refreshEvents = ['focus', 'input', 'click', 'select', 'keyup']
  field.setAttribute('aria-autocomplete', 'list')
  for (const event of refreshEvents) field.addEventListener(event, refresh)
  field.addEventListener('keydown', key, true)
  field.addEventListener('blur', blur)
  field.addEventListener('compositionstart', compositionStart)
  field.addEventListener('compositionend', compositionEnd)
  cleanup(() => {
    for (const event of refreshEvents) field.removeEventListener(event, refresh)
    field.removeEventListener('keydown', key, true)
    field.removeEventListener('blur', blur)
    field.removeEventListener('compositionstart', compositionStart)
    field.removeEventListener('compositionend', compositionEnd)
    for (const attribute of ['aria-autocomplete', 'aria-controls', 'aria-activedescendant']) field.removeAttribute(attribute)
    blur()
  })
}, { immediate: true })

watch(() => props.disabled, refresh)
watch([matches, active, () => props.field], ([names, index, field]) => {
  if (!field) return
  if (!names.length) {
    field.removeAttribute('aria-controls')
    field.removeAttribute('aria-activedescendant')
  } else {
    active.value = Math.min(index, names.length - 1)
    field.setAttribute('aria-controls', id)
    field.setAttribute('aria-activedescendant', id + '-' + active.value)
  }
}, { flush: 'post' })
</script>

<template>
  <ul v-if="matches.length" :id="id" class="idea-image-suggestions" role="listbox" :aria-label="t('Bilder in dieser Idee')">
    <li v-for="(name, index) in matches" :id="id + '-' + index" :key="name" role="option" :aria-selected="index === active"
        @pointermove="active = index" @mousedown.prevent @click="choose(name)">
      <ImageIcon :size="14" aria-hidden="true" /><span>{{ name }}</span>
    </li>
  </ul>
</template>
