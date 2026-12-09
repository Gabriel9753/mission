<script lang="ts">
export type PlanningEvent = { day: string; kind: 'idea' | 'goal'; id: number; title: string; created: boolean }
</script>

<script setup lang="ts">
import { ref } from 'vue'
import { RouterLink } from 'vue-router'
import { ChevronDown, Flag, Lightbulb } from '@lucide/vue'
import { t } from '../../shared/i18n/language'

defineProps<{ events: PlanningEvent[] }>()
const expanded = ref(false)
const limit = 3
</script>

<template>
  <section class="week-day-activity" :aria-label="t('Tagesaktivität')">
    <h3>{{ t('Tagesaktivität') }}</h3>
    <ul>
      <li v-for="event in (expanded ? events : events.slice(0, limit))" :key="event.kind + '-' + event.id">
        <RouterLink :to="event.kind === 'idea' ? { name: 'ideas', query: { idee: String(event.id) } } : { name: 'goals', query: { ziel: String(event.id) } }"
                    :title="event.title || t(event.kind === 'idea' ? 'Idee' : 'Ziel')">
          <Lightbulb v-if="event.kind === 'idea'" :size="14" :aria-label="t('Idee')" /><Flag v-else :size="14" :aria-label="t('Ziel')" />
          <span><strong>{{ event.title || t(event.kind === 'idea' ? 'Idee' : 'Ziel') }}</strong><small>{{ t(event.created ? 'Neu' : 'Aktualisiert') }}</small></span>
        </RouterLink>
      </li>
    </ul>
    <button v-if="events.length > limit" type="button" class="week-activity-more" :aria-expanded="expanded" @click="expanded = !expanded">
      {{ expanded ? t('Weniger anzeigen') : t('Mehr anzeigen') + ' (' + (events.length - limit) + ')' }}<ChevronDown :size="13" aria-hidden="true" />
    </button>
  </section>
</template>
