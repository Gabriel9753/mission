<script setup lang="ts">
import { textFilter } from '../shared/textFilter'
import { t } from '../shared/i18n/language'
import { computed, nextTick, onMounted, onUnmounted, ref, useId, type Component } from 'vue'
import { useRoute, useRouter, type RouteLocationRaw } from 'vue-router'
import { Activity, CalendarPlus, Paperclip, ArrowLeft, CornerDownLeft, Crosshair, Database, Keyboard, Lightbulb, Plus, Search, UserRound, Users, X } from '@lucide/vue'
import { account } from './session'
import { accountShortcut, captureRoute, captureShortcut, databaseShortcut, databaseURL, focusRoute, focusShortcut, managementRoute, managementShortcut, newTaskRoute, workspaceGroups } from './navigation'

type Command = { label: string; hint: string; icon: Component } & ({ route: RouteLocationRaw } | { href: string })

defineProps<{ hiddenTrigger?: boolean }>()
const router = useRouter()
const route = useRoute()
const dialog = ref<HTMLDialogElement>()
const search = ref<HTMLInputElement>()
const listId = useId()
const query = ref('')
const selection = ref(0)
const showHelp = ref(false)
let goUntil = 0
const available = computed<Command[]>(() => [
  { label: 'Neue Aufgabe', route: newTaskRoute(route), hint: 'N', icon: Plus },
  { label: 'Gedanke festhalten', route: captureRoute(route.fullPath), hint: captureShortcut, icon: Lightbulb },
  { label: 'Neue Idee', route: captureRoute(route.fullPath, 'idee'), hint: '', icon: Lightbulb },
  { label: 'Neue Aktivität', route: { name: 'activities', query: { neu: '1' } }, hint: '', icon: Activity },
  { label: 'Zeit nachtragen', route: { name: 'log', query: { neu: '1' } }, hint: '', icon: CalendarPlus },
  { label: 'In Mission suchen', route: { name: 'search' }, hint: '/', icon: Search },
  route.name === 'focus'
    ? { label: 'Fokus verlassen und pausieren', route: { name: 'home' }, hint: focusShortcut, icon: ArrowLeft }
    : { label: 'Fokus öffnen', route: focusRoute(route.name), hint: focusShortcut, icon: Crosshair },
  ...workspaceGroups.flat().map(item => ({ label: item.command, route: { name: item.name }, hint: item.hint, icon: item.icon })),
  ...(account.value?.admin ? [
    { label: 'Konten verwalten', route: managementRoute, hint: managementShortcut, icon: Users },
    { label: 'Datenbank öffnen', href: databaseURL, hint: databaseShortcut, icon: Database },
  ] : []),
  { label: 'Anhänge verwalten', route: { name: 'account', query: { tab: 'files' } }, hint: '', icon: Paperclip },
  { label: 'Konto öffnen', route: { name: 'account' }, hint: accountShortcut, icon: UserRound },
])
const filtered = computed(() => {
  const term = query.value.trim()
  if (!term) return available.value
  const matches = textFilter(term)
  return [...available.value.filter(cmd => cmd.hint !== '/' && matches(t(cmd.label))), searchCommand()]
})

function searchCommand(): Command {
  return { label: 'In Mission suchen', route: { name: 'search', query: { q: query.value.trim() || undefined } }, hint: t('Strg / ⌘') + ' Enter', icon: Search }
}

function enter(event: KeyboardEvent) {
  if (event.isComposing) return
  event.preventDefault()
  if (event.ctrlKey || event.metaKey) run(searchCommand())
  else run()
}

function open(help = false) {
  query.value = ''
  selection.value = 0
  showHelp.value = help
  if (!dialog.value?.open) dialog.value?.showModal()
  if (!help) void nextTick(() => search.value?.focus())
}

function toggleHelp() {
  showHelp.value = !showHelp.value
  if (!showHelp.value) void nextTick(() => search.value?.focus())
}

function run(cmd = filtered.value[selection.value]) {
  if (!cmd) return
  dialog.value?.close()
  if ('href' in cmd) window.open(cmd.href, '_blank', 'noopener')
  else if (typeof cmd.route === 'object' && 'name' in cmd.route && cmd.route.name === route.name && cmd.route.query?.neu) void router.replace(cmd.route)
  else void router.push(cmd.route)
}

function scroll(direction: number) {
  selection.value = Math.min(Math.max(0, filtered.value.length - 1), Math.max(0, selection.value + direction))
  document.getElementById(listId + '-' + selection.value)?.scrollIntoView({ block: 'nearest' })
}

function shortcut(event: KeyboardEvent) {
  if (event.defaultPrevented || event.repeat || event.isComposing) return
  if (!dialog.value?.open && document.querySelector('dialog[open]')) return
  const key = event.key.toLowerCase()
  if (key === 'k' && (event.ctrlKey || event.metaKey)) {
    event.preventDefault()
    if (dialog.value?.open) dialog.value.close()
    else open()
    return
  }
  if (dialog.value?.open || event.ctrlKey || event.metaKey || event.altKey ||
      (event.target instanceof HTMLElement && event.target.closest('input, textarea, select, [contenteditable]'))) return
  if (key === 'n' && event.shiftKey) {
    event.preventDefault()
    run(available.value.find(cmd => cmd.hint === captureShortcut))
    return
  }
  if (performance.now() < goUntil) {
    goUntil = 0
    const command = available.value.find(cmd => cmd.hint.toLowerCase() === 'g ' + key)
    if (command) {
      event.preventDefault()
      run(command)
      return
    }
  }
  if (key === 'g' || key === '?') {
    event.preventDefault()
    if (key === 'g') goUntil = performance.now() + 1300
    else open(true)
    return
  }
  if (key === 'n' || key === '/' || key === focusShortcut.toLowerCase()) {
    event.preventDefault()
    run(available.value.find(cmd => cmd.hint.toLowerCase() === key))
  }
}

onMounted(() => window.addEventListener('keydown', shortcut))
onUnmounted(() => window.removeEventListener('keydown', shortcut))
</script>

<template>
  <button v-if="!hiddenTrigger" class="secondary command-button" :aria-label="t('Befehle suchen')" aria-keyshortcuts="Control+K Meta+K" aria-haspopup="dialog" @click="open()"><Search :size="16" /> <span>{{ t('Suchen') }}</span> <kbd>{{ t('Strg K') }}</kbd></button>
  <dialog ref="dialog" class="command-dialog panel" aria-labelledby="command-title">
    <header class="command-header"><h2 id="command-title">{{ showHelp ? t('Tastaturkürzel') : t('Befehle') }}</h2>
      <div class="actions">
        <button class="action-button command-mode" :aria-pressed="showHelp" @click="toggleHelp"><Keyboard :size="16" />{{ showHelp ? t('Befehle') : t('Kürzel') }}</button>
        <button class="icon-button" :aria-label="t('Schließen')" @click="dialog?.close()"><X :size="18" /></button>
      </div>
    </header>
    <template v-if="showHelp">
      <dl class="shortcut-list">
        <div v-if="route.name === 'focus'"><dt>{{ t('Weiterlaufen lassen') }}</dt><dd><kbd>B</kbd></dd></div>
        <div v-for="cmd in available.filter(item => item.hint)" :key="cmd.label"><dt>{{ t(cmd.label) }}</dt><dd><kbd>{{ cmd.hint }}</kbd></dd></div>
        <div><dt>{{ t('Zwischen Aufgaben wechseln') }}</dt><dd><kbd>↑</kbd> <kbd>↓</kbd> <kbd>←</kbd> <kbd>→</kbd></dd></div>
        <div><dt>{{ t('Aufgabe verschieben') }}</dt><dd><kbd>Alt</kbd> {{ t('+ Pfeiltaste') }}</dd></div>
        <div><dt>{{ t('Aufgabe erledigen oder öffnen') }}</dt><dd><kbd>X</kbd></dd></div>
        <div><dt>{{ t('Timer für die Aufgabe') }}</dt><dd><kbd>T</kbd></dd></div>
        <div><dt>{{ t('Fokus-Timer pausieren oder fortsetzen') }}</dt><dd><kbd>{{ t('Leertaste') }}</kbd></dd></div>
        <div><dt>{{ t('Löschen öffnen') }}</dt><dd><kbd>{{ t('Entf') }}</kbd></dd></div>
        <div><dt>{{ t('Idee speichern') }}</dt><dd><kbd>{{ t('Strg / ⌘') }}</kbd> + <kbd>S</kbd></dd></div>
        <div><dt>{{ t('Aufgabe oder Reflexion speichern') }}</dt><dd><kbd>{{ t('Strg / ⌘') }}</kbd> + <kbd>Enter</kbd></dd></div>
      </dl>
    </template>
    <template v-else>
    <label class="command-search"><Search :size="20" aria-hidden="true" />
      <input ref="search" v-model="query" maxlength="128" autofocus autocomplete="off" role="combobox" aria-autocomplete="list" aria-expanded="true"
             :aria-controls="listId" :aria-activedescendant="filtered[selection] ? listId + '-' + selection : undefined"
             :placeholder="t('Befehl suchen')" :aria-label="t('Befehl suchen')"
             @input="selection = 0" @keydown.down.prevent="scroll(1)" @keydown.up.prevent="scroll(-1)" @keydown.enter="enter">
    </label>
    <ul :id="listId" role="listbox" :aria-label="t('Befehle')" class="command-list">
      <li v-for="(cmd, index) in filtered" :id="listId + '-' + index" :key="cmd.label" role="option" class="command-item"
          :aria-selected="index === selection" @mousedown.prevent @pointermove="selection = index" @click="run(cmd)">
        <component :is="cmd.icon" :size="17" aria-hidden="true" /><span>{{ t(cmd.label) }}</span><kbd v-if="cmd.hint">{{ cmd.hint }}</kbd>
      </li>
    </ul>
    <p v-if="!filtered.length" role="status" class="command-empty">{{ t('Kein passender Befehl.') }}</p>
    <footer class="command-footer" aria-hidden="true"><span>↑ ↓ &nbsp;{{ t('Auswählen') }}</span><span><CornerDownLeft :size="13" /> {{ t('Öffnen') }}</span></footer>
    </template>
  </dialog>
</template>
