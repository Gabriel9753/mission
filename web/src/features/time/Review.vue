<script setup lang="ts">
import ModuleHeading from '../../shared/ui/ModuleHeading.vue'
import { computed, ref, watch } from 'vue'
import { CalendarClock, CalendarDays, Feather, Flag } from '@lucide/vue'
import { t } from '../../shared/i18n/language'
import { dateLabel, duration, weekLabel, type CalendarDay } from '../../shared/planner'
import PeriodNav from './PeriodNav.vue'
import TrendLine from './TrendLine.vue'
import WeeklyReflection from './WeeklyReflection.vue'
import EmptyState from '../../shared/ui/EmptyState.vue'
import type { Reflection } from '../../app/editingSession'
import { usePeriodData, usePeriodRoute } from './periodView'

type GoalHours = { id: number; title: string; color: string; seconds: number; targetMinutes: number }
type Trend = { week: string; seconds: number; averageSeconds: number }
type Review = { activities: { id: number; title: string; seconds: number }[]; week: string; today: string; days: CalendarDay[]; goals: GoalHours[]; goalSeconds: number; otherSeconds: number; reflection: Reflection; trend: Trend[] }

const result = ref<Review>()
const journal = ref<InstanceType<typeof WeeklyReflection>>()
const showAllGoals = ref(false)
const { active, day, selectDay } = usePeriodRoute()
const { load, readError, switching } = usePeriodData<Review>(
  () => active.value ? '/review?day=' + day.value : '',
  review => { result.value = review },
)
watch(() => result.value?.week, () => { showAllGoals.value = false })

const total = computed(() => (result.value?.goalSeconds ?? 0) + (result.value?.otherSeconds ?? 0))
const activities = computed(() => [...(result.value?.activities ?? [])].sort((a, b) => b.seconds - a.seconds))
const target = computed(() => result.value?.goals.reduce((sum, goal) => sum + goal.targetMinutes * 60, 0) ?? 0)
const ratio = computed(() => total.value ? Math.round((result.value!.goalSeconds / total.value) * 100) : 0)
const daysSoFar = computed(() => result.value?.days.filter(item => item.date <= result.value!.today).length ?? 0)
const average = computed(() => daysSoFar.value ? Math.floor(result.value!.goalSeconds / daysSoFar.value) : 0)
const dayMax = computed(() => Math.max(1, ...(result.value?.days ?? []).map(item => item.goalSeconds + item.otherSeconds)))
const trendMax = computed(() => Math.max(1, ...(result.value?.trend ?? []).map(week => Math.max(week.seconds, week.averageSeconds))))
const trendAverages = computed(() => (result.value?.trend ?? []).map(item => item.averageSeconds))
const goals = computed(() => (result.value?.goals ?? []).filter(goal => goal.seconds || goal.targetMinutes)
  .sort((a, b) => b.seconds - a.seconds || b.targetMinutes - a.targetMinutes || a.title.localeCompare(b.title)))
const visibleGoals = computed(() => showAllGoals.value ? goals.value : goals.value.slice(0, 5))

function dayDescription(item: CalendarDay) {
  const date = dateLabel(item.date, { weekday: 'long', day: 'numeric', month: 'long' })
  return `${date} · ${t('Zielzeit')} ${duration(item.goalSeconds)} · ${t('Sonstige Zeit')} ${duration(item.otherSeconds)} · ${t('Im Kalender öffnen')}`
}

function compactTime(seconds: number) {
  if (!seconds) return '—'
  const minutes = Math.floor(seconds / 60)
  if (!minutes) return '<1m'
  const hours = Math.floor(minutes / 60)
  const rest = minutes % 60
  return (hours ? hours + 'h' : '') + (rest ? rest + 'm' : '')
}
</script>

<template>
  <div class="review-page" :aria-busy="switching">
    <header class="review-header">
      <ModuleHeading>{{ t('Wochenrückblick') }}</ModuleHeading>
      <div v-if="result" class="review-header-actions">
        <PeriodNav :day="day || result.week" :loading="switching" :step="7" :current-label="t('Diese Woche')" @change="selectDay" />
        <button type="button" class="secondary action-button review-jump" :disabled="switching" @click="journal?.focus()">
          <Feather :size="16" aria-hidden="true" />{{ t('Zur Reflexion') }}
        </button>
      </div>
    </header>
    <p v-if="readError" class="notice" role="alert">{{ t(readError) }} <button type="button" class="secondary" @click="load">{{ t('Neu laden') }}</button></p>
    <template v-if="result">
      <dl class="review-summary" :aria-label="t('Wochenübersicht')">
        <div class="panel review-metric review-metric-main">
          <dt><Flag :size="15" aria-hidden="true" />{{ t('Zielzeit') }}</dt>
          <dd>{{ duration(result.goalSeconds) }}</dd>
          <template v-if="target">
            <small>{{ t('von') }} {{ duration(target) }} {{ t('Wochenpensum') }}</small>
            <progress :max="target" :value="Math.min(result.goalSeconds, target)" :aria-label="t('Wochenpensum')"></progress>
          </template>
        </div>
        <div class="panel review-metric">
          <dt>{{ t('Erfasste Zeit') }}</dt>
          <dd>{{ duration(total) }}</dd>
          <small v-if="total">{{ ratio }} % {{ t('Zielarbeit') }}</small>
        </div>
        <div class="panel review-metric">
          <dt>{{ t('Tagesdurchschnitt') }}</dt>
          <dd>{{ duration(average) }}</dd>
          <small>{{ t('Zielzeit pro Tag') }}</small>
        </div>
      </dl>
      <section v-if="activities.length" class="panel review-chart-panel">
        <h2>{{ t('Aktivitäten') }}</h2>
        <ul class="review-goal-list">
          <li v-for="item in activities" :key="item.id" class="review-goal-line">
            <strong>{{ item.title }}</strong><span>{{ duration(item.seconds) }}</span>
          </li>
        </ul>
      </section>

      <div v-if="total || goals.length" class="review-grid" :class="{ 'review-with-goals': goals.length }">
        <section class="panel review-chart-panel" aria-labelledby="review-days">
          <header class="review-section-head">
            <h2 id="review-days">{{ t('Zeit pro Tag') }}</h2>
            <div v-if="total" class="review-legend">
              <span><i class="review-key-goal"></i>{{ t('Zielzeit') }}</span><span><i class="review-key-other"></i>{{ t('Sonstige Zeit') }}</span>
            </div>
          </header>
          <ul v-if="total" class="review-chart review-daily-chart">
            <li v-for="item in result.days" :key="item.date" :class="{ 'review-chart-current': item.date === result.today }">
              <RouterLink class="review-chart-item" :to="{ name: 'log', query: { ansicht: 'tag', tag: item.date } }" :aria-label="dayDescription(item)" :title="dayDescription(item)">
                <strong aria-hidden="true">
                  <span class="review-chart-full">{{ item.goalSeconds || item.otherSeconds ? duration(item.goalSeconds + item.otherSeconds) : '—' }}</span>
                  <span class="review-chart-short">{{ compactTime(item.goalSeconds + item.otherSeconds) }}</span>
                </strong>
                <span class="bar-track" aria-hidden="true">
                  <span class="review-day-stack">
                    <span v-if="item.goalSeconds" class="review-bar-goal" :style="{ height: item.goalSeconds / dayMax * 100 + '%' }"></span>
                    <span v-if="item.otherSeconds" class="review-bar-other" :style="{ height: item.otherSeconds / dayMax * 100 + '%' }"></span>
                  </span>
                </span>
                <span class="review-chart-tick">{{ dateLabel(item.date, { weekday: 'short' }) }}</span>
              </RouterLink>
            </li>
          </ul>
          <div v-else class="review-no-time">
            <p>{{ t('Noch keine Zeit in dieser Woche') }}</p>
            <RouterLink class="button secondary compact" :to="{ name: 'log', query: { tag: result.week, ansicht: 'woche' } }"><CalendarDays :size="15" />{{ t('Kalender öffnen') }}</RouterLink>
          </div>
        </section>
        <section v-if="goals.length" class="panel review-chart-panel review-goals-panel" aria-labelledby="review-goals">
          <h2 id="review-goals">{{ t('Zeit pro Ziel') }}</h2>
          <ul class="review-goal-list">
            <li v-for="goal in visibleGoals" :key="goal.id" :class="'goal-' + goal.color">
              <div class="review-goal-line">
                <strong><i aria-hidden="true"></i>{{ goal.title }}</strong>
                <span>{{ duration(goal.seconds) }}<small v-if="goal.targetMinutes"> / {{ duration(goal.targetMinutes * 60) }}</small></span>
              </div>
              <progress v-if="goal.targetMinutes" :max="goal.targetMinutes * 60" :value="Math.min(goal.seconds, goal.targetMinutes * 60)"
                        :aria-label="goal.title + ' · ' + t('Wochenpensum')"></progress>
            </li>
          </ul>
          <button v-if="goals.length > 5" type="button" class="secondary compact" :aria-expanded="showAllGoals" @click="showAllGoals = !showAllGoals">
            {{ t(showAllGoals ? 'Weniger Ziele anzeigen' : 'Weitere Ziele anzeigen') }}
          </button>
        </section>
      </div>
      <EmptyState v-else :icon="CalendarClock" :title="t('Noch keine Zeit in dieser Woche')">
        <RouterLink class="button secondary compact" :to="{ name: 'log', query: { tag: result.week, ansicht: 'woche' } }">{{ t('Kalender öffnen') }}</RouterLink>
      </EmptyState>

      <WeeklyReflection :key="result.week" ref="journal" :week="result.week" :reflection="result.reflection" :switching="switching" />

      <section v-if="result.trend.some(item => item.seconds || item.averageSeconds)" class="panel review-chart-panel review-trend" aria-labelledby="weekly-trend">
        <header class="review-section-head"><h2 id="weekly-trend">{{ t('Zielzeit im Verlauf') }}</h2><div class="review-legend"><span><i class="review-key-average"></i>{{ t('4-Wochen-Schnitt') }}</span></div></header>
        <div class="trend-plot">
          <ul class="review-chart trend-chart">
            <li v-for="item in result.trend" :key="item.week" :class="{ 'review-chart-current': item.week === result.week }">
              <button type="button" class="review-chart-item" :aria-current="item.week === result.week ? 'true' : undefined"
                      :title="weekLabel(item.week) + ' · ' + duration(item.seconds)" @click="selectDay(item.week)">
                <strong aria-hidden="true"><span class="review-chart-full">{{ item.seconds ? duration(item.seconds) : '—' }}</span><span class="review-chart-short">{{ compactTime(item.seconds) }}</span></strong>
                <span class="bar-track" aria-hidden="true"><span class="review-trend-bar" :style="{ height: item.seconds / trendMax * 100 + '%' }"></span></span>
                <span class="review-chart-tick">{{ dateLabel(item.week, { day: 'numeric', month: 'numeric' }) }}</span>
                <span class="sr-only">{{ weekLabel(item.week) }} · {{ duration(item.seconds) }} · {{ t('4-Wochen-Schnitt') }} {{ duration(item.averageSeconds) }}</span>
              </button>
            </li>
          </ul>
          <TrendLine :values="trendAverages" :maximum="trendMax" />
        </div>
      </section>
    </template>
    <p v-else-if="!readError" role="status">{{ t('Lädt …') }}</p>
  </div>
</template>
