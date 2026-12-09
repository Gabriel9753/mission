<script setup lang="ts">
import { onMounted, onUnmounted, ref, useId } from 'vue'
import { X } from '@lucide/vue'
import { t } from '../../shared/i18n/language'

defineProps<{ label: string; active?: boolean }>()
const emit = defineEmits<{ open: [] }>()
const details = ref<HTMLDetailsElement>()
const heading = useId()
let timer: ReturnType<typeof setTimeout>
let hoverDelay: ReturnType<typeof setTimeout>
let hoverOpened = false
function cancelHover() { clearTimeout(hoverDelay) }

function resetTimer() {
  clearTimeout(timer)
  timer = setTimeout(() => {
    if (details.value?.open && !details.value.querySelector('.focus-dock-panel')?.contains(document.activeElement)) details.value.open = false
  }, 30_000)
}

function hover(event: PointerEvent) {
  if (event.pointerType !== 'mouse' || !matchMedia('(hover: hover)').matches || details.value?.open) return
  clearTimeout(hoverDelay)
  hoverDelay = setTimeout(() => {
    if (!details.value || details.value.open) return
    const editing = document.activeElement?.closest('.focus-dock-panel')
    if (editing && !details.value.contains(editing)) return
    hoverOpened = true
    details.value.open = true
  }, 250)
}

function toggleFromTrigger(event: MouseEvent) {
  clearTimeout(hoverDelay)
  if (hoverOpened && details.value?.open && event.detail) event.preventDefault()
  hoverOpened = false
  resetTimer()
}

function dismiss() {
  if (!details.value?.open) return
  details.value.open = false
  details.value.querySelector('summary')?.focus()
}

function close(event: KeyboardEvent) {
  if (!details.value?.open || event.defaultPrevented) return
  event.preventDefault()
  event.stopPropagation()
  dismiss()
}

function onToggle() {
  if (details.value?.open) { resetTimer(); emit('open') }
  else { hoverOpened = false; clearTimeout(timer) }
}

function outside(event: PointerEvent) {
  if (details.value?.open && event.target instanceof Node && !details.value.contains(event.target)) details.value.open = false
}

onMounted(() => document.addEventListener('pointerdown', outside))
onUnmounted(() => { clearTimeout(timer); clearTimeout(hoverDelay); document.removeEventListener('pointerdown', outside) })
</script>

<template>
  <details ref="details" name="focus-tool" class="focus-dock" @toggle="onToggle" @keydown.esc="close">
    <summary class="focus-dock-trigger" :class="{ 'focus-dock-active': active }" :title="label" @pointerenter="hover" @pointerleave="cancelHover" @click="toggleFromTrigger">
      <slot name="icon" />
      <span>{{ label }}</span>
    </summary>
    <div class="focus-dock-panel" role="group" :aria-labelledby="heading" @input="resetTimer" @focusout="resetTimer" @pointerenter="resetTimer">
      <header class="focus-dock-heading">
        <h2 :id="heading">{{ label }}</h2>
        <div class="focus-dock-heading-actions">
          <slot name="header-actions" />
          <button type="button" class="icon-button focus-tool-close" :aria-label="t('Schließen')" :title="t('Schließen')" @click="dismiss"><X :size="16" /></button>
        </div>
      </header>
      <div class="focus-dock-body"><slot /></div>
    </div>
  </details>
</template>
