<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref, useId, watch } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import { Flag, Lightbulb, ListTodo, Plus } from '@lucide/vue'
import { t } from '../shared/i18n/language'
import { captureRoute, newTaskRoute } from './navigation'

const route = useRoute()
const root = ref<HTMLElement>()
const trigger = ref<HTMLButtonElement>()
const list = ref<HTMLElement>()
const open = ref(false)
const id = useId()
const choices = computed(() => [
  { label: 'Idee', icon: Lightbulb, to: captureRoute(route.fullPath, 'idee') },
  { label: 'Aufgabe', icon: ListTodo, to: newTaskRoute(route) },
  { label: 'Ziel', icon: Flag, to: { name: 'goals', query: { neu: '1' } } },
])

function toggle(last = false) {
  open.value = !open.value
  if (open.value) {
    void nextTick(() => {
      const links = list.value?.querySelectorAll('a')
      if (links?.length) links[last ? links.length - 1 : 0]?.focus()
    })
  }
}

function close() { open.value = false }

function outside(event: Event) {
  if (open.value && event.target instanceof Node && !root.value?.contains(event.target)) close()
}

function keyboard(event: KeyboardEvent) {
  if (event.key === 'Escape' && open.value) {
    event.preventDefault()
    event.stopPropagation()
    close()
    trigger.value?.focus()
    return
  }
  if (!['ArrowDown', 'ArrowUp', 'Home', 'End'].includes(event.key)) return
  event.preventDefault()
  event.stopPropagation()
  if (!open.value) {
    toggle(event.key === 'ArrowUp' || event.key === 'End')
    return
  }
  const links = Array.from(list.value?.querySelectorAll('a') ?? [])
  if (!links.length) return
  const current = links.findIndex(link => link === document.activeElement)
  const step = event.key === 'ArrowUp' ? -1 : 1
  const index = event.key === 'Home' ? 0 : event.key === 'End' ? links.length - 1
    : current < 0 ? (step === 1 ? 0 : links.length - 1) : (current + step + links.length) % links.length
  links[index]?.focus()
}

watch(() => route.fullPath, close)
onMounted(() => {
  document.addEventListener('pointerdown', outside)
  document.addEventListener('focusin', outside)
})
onUnmounted(() => {
  document.removeEventListener('pointerdown', outside)
  document.removeEventListener('focusin', outside)
})
</script>

<template>
  <div ref="root" class="capture-launcher" @keydown="keyboard">
    <button ref="trigger" class="capture-launcher-plus primary" type="button" :aria-label="t('Erstellen')" :title="t('Erstellen')"
            :aria-expanded="open" :aria-controls="id" @click="toggle()">
      <Plus :size="23" aria-hidden="true" />
    </button>
    <nav v-show="open" :id="id" ref="list" class="capture-launcher-choices" :aria-label="t('Erstellen')">
      <RouterLink v-for="choice in choices" :key="choice.label" :to="choice.to" @click="close">
        <component :is="choice.icon" :size="18" aria-hidden="true" />
        {{ t(choice.label) }}
      </RouterLink>
    </nav>
  </div>
</template>

<style scoped>
.capture-launcher {
  position: fixed;
  z-index: 9;
  inset-inline-end: calc(clamp(.9rem, 2.4vw, 2rem) + env(safe-area-inset-right));
  bottom: calc(1.15rem + env(safe-area-inset-bottom));
  display: grid;
}
.capture-launcher-plus {
  display: grid;
  place-items: center;
  width: 3rem;
  height: 3rem;
  padding: 0;
  border-radius: 100%;
  box-shadow: 0 .28rem 1rem #0003;
}
.capture-launcher-plus svg { transition: transform 160ms ease; }
.capture-launcher-plus[aria-expanded=true] svg { transform: rotate(45deg); }
.capture-launcher-choices {
  position: absolute;
  inset: auto 0 calc(100% + .56rem) auto;
  display: grid;
  gap: .12rem;
  width: min(11rem, calc(100dvw - 2rem));
  padding: .3rem;
  border: 1px solid var(--line);
  border-radius: .75rem;
  background: var(--surface);
  box-shadow: 0 .45rem 1.65rem #0004;
}
.capture-launcher-choices a {
  display: flex;
  gap: .58rem;
  align-items: center;
  min-height: 2.75rem;
  padding: .35rem .62rem;
  border-radius: .45rem;
  color: var(--ink);
  font-size: .88rem;
  font-weight: 570;
  text-decoration: none;
}
.capture-launcher-choices a:is(:hover, :focus-visible) { background: var(--surface-raised); }
.capture-launcher-choices a:focus-visible { outline-offset: -2px; }
.capture-launcher-choices svg { color: var(--accent); flex: none; }
@media (max-width: 42rem) {
  .capture-launcher { bottom: calc(4.6rem + env(safe-area-inset-bottom)); }
}
@media (prefers-reduced-motion: reduce) {
  .capture-launcher-plus svg { transition: none; }
}
</style>
