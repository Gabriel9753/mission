<script setup lang="ts">
import { nextTick, ref, useId, watch } from 'vue'
import { useRoute } from 'vue-router'
import { t } from '../i18n/language'

const route = useRoute()
const help: Record<string, string> = {
  home: 'Hier steht dein Tagesplan. Sortiere die Aufgaben nach Priorität und starte den Fokus für die nächste Aufgabe.',
  inbox: 'Sammle Aufgaben, die noch keinen Termin haben. Ordne sie einem Ziel zu oder ziehe sie in deinen Tagesplan.',
  plan: 'Verteile deine Aufgaben auf die Woche. Ziehe eine Aufgabe auf einen anderen Tag, wenn sich dein Plan ändert.',
  ideas: 'Halte Gedanken, Links und Dateien fest. Öffne eine Idee zum Schreiben, sortiere sie in Collections ein oder erstelle daraus eine Aufgabe.',
  log: 'Hier siehst du deine Zeitbuchungen. Wähle einen Block zum Bearbeiten oder markiere einen freien Zeitraum zum Nachtragen.',
  goals: 'Bündle Aufgaben und Aktivitäten unter einem Ziel. Lege ein Wochenpensum fest und verfolge die gebuchte Zeit.',
  review: 'Vergleiche deine gebuchte Zeit mit dem Wochenpensum. Halte in der Reflexion fest, was gut lief und was du ändern möchtest.',
  history: 'Finde erledigte Aufgaben und archivierte Inhalte wieder. Filtere die Liste oder stelle einen Eintrag wieder her.',
  activities: 'Erfasse wiederkehrende Tätigkeiten wie Meetings, ohne sie abzuhaken. Starte einen Timer oder buche Zeit nach. Öffne die Aktivität für frühere Buchungen und Notizen.',
}
const id = useId()
const visible = ref(false)
const anchor = ref<HTMLButtonElement>()
const tooltip = ref<HTMLElement>()
const position = ref({})
let pinned = false
function hide() {
  visible.value = false
  pinned = false
}
watch(visible, (open, _, cleanup) => {
  if (!open) return
  const outside = (e: PointerEvent) => { if (!anchor.value?.contains(e.target as Node)) hide() }
  document.addEventListener('pointerdown', outside)
  window.addEventListener('scroll', hide, true)
  window.addEventListener('resize', hide)
  cleanup(() => {
    document.removeEventListener('pointerdown', outside)
    window.removeEventListener('scroll', hide, true)
    window.removeEventListener('resize', hide)
  })
})
async function show() {
  visible.value = true
  await nextTick()
  if (!visible.value || !anchor.value || !tooltip.value) return
  const box = anchor.value.getBoundingClientRect()
  const { width, height } = tooltip.value.getBoundingClientRect()
  const left = Math.max(12, Math.min(box.left, innerWidth - width - 12))
  const below = box.bottom + 10
  const top = below + height <= innerHeight - 12 ? below : Math.max(12, box.top - height - 10)
  position.value = { left: left + 'px', top: top + 'px' }
}
function toggle() {
  if (pinned) hide()
  else {
    pinned = true
    void show()
  }
}
</script>

<template>
  <h1><button ref="anchor" class="heading-help" type="button" :aria-describedby="id" :aria-expanded="visible"
    @pointerenter="$event.pointerType === 'mouse' && show()" @pointerleave="!pinned && hide()"
    @focus="show" @blur="hide" @keydown.esc="hide" @click="toggle"><slot /></button></h1>
  <Teleport to="body">
    <div v-show="visible" ref="tooltip" :id="id" class="module-help" role="tooltip" :style="position" @click="hide">{{ t(help[String(route.name)]) }}</div>
  </Teleport>
</template>

<style scoped>
.heading-help { background: none; border: 0; border-radius: 0; color: inherit; font: inherit; letter-spacing: inherit; text-align: inherit; min-height: 0; padding: 0 0 .18em; cursor: help; text-decoration: underline; text-decoration-color: var(--accent); text-decoration-thickness: .06em; text-underline-offset: .16em; }
.module-help { position: fixed; z-index: 110; width: min(330px, calc(100vw - 24px)); padding: .8rem 1rem; border: 1px solid var(--line); background: var(--surface-raised); color: var(--ink); font-size: .85rem; line-height: 1.55; border-radius: .65rem; box-shadow: 0 .5rem 1.8rem #0003; }
</style>
