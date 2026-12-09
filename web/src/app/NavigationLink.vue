<script setup lang="ts">
import { useRoute } from 'vue-router'
import { ideaComposerRequest, type WorkspaceDestination } from './navigation'
import { t } from '../shared/i18n/language'

const props = defineProps<{ item: WorkspaceDestination; short?: boolean }>()
const route = useRoute()
function refocusIdea(event: MouseEvent) {
  if (props.item.name === 'ideas' && route.name === 'ideas' && !route.query.idee &&
      event.button === 0 && !event.altKey && !event.ctrlKey && !event.metaKey && !event.shiftKey) {
    window.dispatchEvent(new Event(ideaComposerRequest))
  }
}
</script>

<template>
  <RouterLink class="shortcut-link" :to="{ name: item.name }" @click="refocusIdea"
              :aria-label="t(item.label)" :aria-description="t('Tastaturkürzel') + ' ' + item.hint">
    <component :is="item.icon" :size="18" aria-hidden="true" />
    <span class="workspace-nav-label">{{ t(short && 'mobileLabel' in item ? item.mobileLabel : item.label) }}</span>
    <span class="nav-hint" aria-hidden="true"><span class="hint-destination">{{ t(item.label) }}</span><kbd>{{ item.hint }}</kbd></span>
  </RouterLink>
</template>
