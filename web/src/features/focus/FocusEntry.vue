<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { Crosshair } from '@lucide/vue'
import { account, api, focusRevision } from '../../app/session'
import { timerTitle, tabTimer, focusSeconds, timerLabel, type FocusState } from '../../shared/planner'
import { focusRoute, focusShortcut } from '../../app/navigation'
import { t } from '../../shared/i18n/language'

const route = useRoute()
const target = computed(() => focusRoute(route.name))
const preferred = computed(() => 'query' in target.value ? target.value.query.aufgabe : undefined)
const preview = ref<FocusState>()
const elapsed = ref(0)
const refresh = ref(0)
let baseline = 0
let ticker: ReturnType<typeof setInterval>
let poll: ReturnType<typeof setInterval>

watch([preferred, () => account.value?.username, focusRevision, refresh], async ([task, username], previous, onCleanup) => {
  if (task !== previous[0] || username !== previous[1]) preview.value = undefined
  if (!username) return
  const controller = new AbortController()
  onCleanup(() => controller.abort())
  try {
    const state = await api<FocusState>(task ? '/focus?goalTaskId=' + task : '/focus', undefined, controller.signal)
    baseline = performance.now()
    elapsed.value = 0
    preview.value = state
  } catch {
    if (!controller.signal.aborted && !preview.value?.entryId) preview.value = undefined
  }
}, { immediate: true })

const time = computed(() => preview.value ? timerLabel(focusSeconds(preview.value, elapsed.value)) : '')
watch(() => timerTitle(preview.value, elapsed.value), value => { tabTimer.value = value }, { immediate: true })
function refreshVisible() { if (!document.hidden) refresh.value++ }

onMounted(() => {
  ticker = setInterval(() => {
    if (preview.value?.entryId) elapsed.value = (performance.now() - baseline) / 1000
  }, 500)
  poll = setInterval(refreshVisible, 30_000)
  document.addEventListener('visibilitychange', refreshVisible)
})
onUnmounted(() => {
  tabTimer.value = ''
  clearInterval(ticker)
  clearInterval(poll)
  document.removeEventListener('visibilitychange', refreshVisible)
})
</script>

<template>
  <RouterLink class="topbar-focus shortcut-link" :to="target" :aria-label="t('Fokus öffnen')" :aria-keyshortcuts="focusShortcut"
              :aria-description="preview?.task ? preview.task.title + ' · ' + time : undefined">
    <Crosshair :size="17" aria-hidden="true" />
    <span class="focus-entry-label">{{ t('Fokus') }}</span>
    <span v-if="preview?.task" class="focus-entry-preview" :class="{ 'focus-entry-live': preview.entryId }" :title="preview.task.title">
      <span>{{ preview.task.title }}</span><span class="focus-entry-clock">{{ time }}</span>
    </span>
    <span class="nav-hint" aria-hidden="true"><kbd>{{ focusShortcut }}</kbd></span>
  </RouterLink>
</template>
