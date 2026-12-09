<script setup lang="ts">
import { t } from '../../shared/i18n/language'
import { ChevronLeft, ChevronRight } from '@lucide/vue'
import { computed } from 'vue'
import { dateLabel, shiftDay, weekLabel, weekStart } from '../../shared/planner'

const props = defineProps<{ day: string; step: number; currentLabel: string; busy?: boolean; loading?: boolean }>()
const label = computed(() => props.step === 7 ? weekLabel(weekStart(props.day))
  : dateLabel(props.day, { weekday: 'short', day: 'numeric', month: 'short' }))
const emit = defineEmits<{ change: [day: string] }>()

function select(event: Event) {
  const day = (event.target as HTMLInputElement).value
  if (day && day !== props.day) emit('change', day)
}
</script>

<template>
  <div class="period-nav" :aria-busy="loading">
    <button type="button" class="icon-button" :aria-label="t('Vorheriger Zeitraum')" :title="t('Vorheriger Zeitraum')"
            :disabled="busy" @click="emit('change', shiftDay(day, -step))"><ChevronLeft :size="17" /></button>
    <label class="period-date">
      <span aria-hidden="true">{{ label }}</span>
      <input type="date" :aria-label="t('Datum wählen')" :value="day" :disabled="busy" @change="select">
    </label>
    <button type="button" class="icon-button" :aria-label="t('Nächster Zeitraum')" :title="t('Nächster Zeitraum')"
            :disabled="busy" @click="emit('change', shiftDay(day, step))"><ChevronRight :size="17" /></button>
    <button type="button" class="secondary period-now" :disabled="busy" @click="emit('change', '')">{{ currentLabel }}</button>
  </div>
</template>
