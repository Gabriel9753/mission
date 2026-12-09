<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { ArrowUpRight, Clock3, Target } from '@lucide/vue'
import { duration, type Goal } from '../../shared/planner'
import { t } from '../../shared/i18n/language'
import PlannerPopover from './PlannerPopover.vue'

const props = defineProps<{
  goals?: Goal[]
  time?: { goal: number; other: number; week: number | null; target: number }
}>()
const remaining = computed(() => (props.goals ?? []).filter(goal => !goal.archived && goal.targetMinutes > 0)
  .map(goal => ({ ...goal, remaining: goal.targetMinutes * 60 - (goal.weekSeconds ?? 0) }))
  .filter(goal => goal.remaining > 0)
  .sort((a, b) => b.remaining - a.remaining || a.title.localeCompare(b.title)))
const limit = 6
</script>

<template>
  <div v-if="time || goals" class="planner-insights">
    <PlannerPopover v-if="time" :label="t('Zielzeit heute') + ' · ' + duration(time.goal)">
      <template #trigger><Clock3 :size="16" aria-hidden="true" /><span>{{ duration(time.goal) }}</span></template>
      <header><Clock3 :size="16" aria-hidden="true" /><h2>{{ t('Zeitübersicht') }}</h2></header>
      <dl class="planner-insight-stats">
        <div><dt>{{ t('Zielzeit heute') }}</dt><dd>{{ duration(time.goal) }}</dd></div>
        <div><dt>{{ t('Ohne Ziel heute') }}</dt><dd>{{ duration(time.other) }}</dd></div>
        <div v-if="time.week != null"><dt>{{ t('Zielzeit diese Woche') }}</dt><dd>{{ duration(time.week) }}</dd></div>
        <div v-if="time.target"><dt>{{ t('Wochenpensum') }}</dt><dd>{{ duration(time.target) }}</dd></div>
      </dl>
      <RouterLink class="planner-insight-link" :to="{ name: 'review' }">{{ t('Zum Wochenrückblick') }}<ArrowUpRight :size="14" aria-hidden="true" /></RouterLink>
    </PlannerPopover>
    <PlannerPopover v-if="goals" :label="t('Offenes Wochenpensum')">
      <template #trigger><Target :size="17" aria-hidden="true" /></template>
      <header><Target :size="16" aria-hidden="true" /><h2>{{ t('Offenes Wochenpensum') }}</h2></header>
      <ul v-if="remaining.length" class="planner-insight-goals">
        <li v-for="goal in remaining.slice(0, limit)" :key="goal.id" :class="'goal-' + goal.color">
          <RouterLink :to="{ name: 'goals', query: { ziel: String(goal.id) } }" :title="goal.title">
            <span>{{ goal.title }}</span><strong>{{ duration(goal.remaining) }}</strong>
          </RouterLink>
        </li>
      </ul>
      <p v-else class="muted planner-insight-empty">{{ t('Für diese Woche sind keine Zielstunden offen.') }}</p>
      <RouterLink v-if="remaining.length > limit" class="planner-insight-link" :to="{ name: 'goals' }">{{ t('Alle Ziele') }}<ArrowUpRight :size="14" aria-hidden="true" /></RouterLink>
    </PlannerPopover>
  </div>
</template>
