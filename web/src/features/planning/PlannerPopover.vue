<script setup lang="ts">
import { computed, ref, useId, watch } from 'vue'

defineProps<{ label: string }>()
const root = ref<HTMLElement>()
const trigger = ref<HTMLButtonElement>()
const id = useId()
const hovering = ref(false)
const focused = ref(false)
const pinned = ref(false)
const open = computed(() => hovering.value || focused.value || pinned.value)

function close() {
  hovering.value = false
  focused.value = false
  pinned.value = false
}

function pointerEnter(event: PointerEvent) {
  if (event.pointerType === 'mouse') hovering.value = true
}

function click() {
  if (pinned.value) close()
  else pinned.value = true
}

function blur(event: FocusEvent) {
  if (event.relatedTarget instanceof Node && root.value?.contains(event.relatedTarget)) return
  close()
}

function escape(event: KeyboardEvent) {
  if (!open.value) return
  event.preventDefault()
  event.stopPropagation()
  trigger.value?.focus({ preventScroll: true })
  close()
}

watch(open, (visible, _, cleanup) => {
  if (!visible) return
  const outside = (event: PointerEvent) => {
    if (event.target instanceof Node && !root.value?.contains(event.target)) close()
  }
  document.addEventListener('pointerdown', outside)
  cleanup(() => document.removeEventListener('pointerdown', outside))
})
</script>

<template>
  <div ref="root" class="planner-popover" @pointerenter="pointerEnter" @pointerleave="hovering = false" @focusout="blur" @keydown.esc="escape">
    <button ref="trigger" type="button" class="secondary action-button planner-popover-trigger" :aria-label="label"
            :aria-expanded="open" :aria-controls="id" @click="click" @focus="focused = trigger?.matches(':focus-visible') ?? false">
      <slot name="trigger" />
    </button>
    <section v-show="open" :id="id" class="planner-popover-card" :aria-label="label">
      <slot />
    </section>
  </div>
</template>
