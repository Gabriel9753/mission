<script setup lang="ts">
import OptionMenu from '../../shared/ui/OptionMenu.vue'
import { t } from '../../shared/i18n/language'
import { computed, ref, watch } from 'vue'
import { Plus, X } from '@lucide/vue'
import { dateLabel, shiftDay, type Rule } from '../../shared/planner'

const props = defineProps<{ start: string | null; existing: boolean }>()
const rule = defineModel<Rule>({ required: true })
const frequencies = computed(() => [
  { value: 'none', label: props.existing ? 'Serie hier beenden' : 'Einmalig' },
  { value: 'daily', label: 'Täglich' },
  { value: 'weekly', label: 'Wöchentlich' },
  { value: 'monthly', label: 'Monatlich' },
] as const)
const skip = ref('')
const days = ['Mo', 'Di', 'Mi', 'Do', 'Fr', 'Sa', 'So']
const weekday = (day: string) => new Date(day + 'T12:00:00Z').getUTCDay() || 7
const minimumSkip = computed(() => props.start ? shiftDay(props.start, 1) : undefined)

watch([() => rule.value.frequency, () => props.start], () => {
  if (rule.value.frequency === 'weekly' && !rule.value.weekdays.length && props.start) {
    rule.value.weekdays = [weekday(props.start)]
  }
})

function addSkip() {
  if (!skip.value || !minimumSkip.value || skip.value < minimumSkip.value || rule.value.skipDates.length >= 60 ||
      rule.value.end && skip.value > rule.value.end || rule.value.skipDates.includes(skip.value)) return
  rule.value.skipDates = [...rule.value.skipDates, skip.value].sort()
  skip.value = ''
}

const preview = computed(() => {
  const start = props.start
  const options = rule.value
  if (!start || start.length !== 10 || !options.every || options.frequency === 'none') return []
  const result = [start]
  const firstDay = Number(start.slice(8, 10))
  const firstMonth = Number(start.slice(0, 4)) * 12 + Number(start.slice(5, 7))
  for (let offset = 1; offset <= 370 && result.length < 4; offset++) {
    const date = shiftDay(start, offset)
    if (options.end && date > options.end) break
    if (options.skipDates.includes(date)) continue
    if (options.frequency === 'daily' && offset % options.every === 0) result.push(date)
    if (options.frequency === 'weekly' && options.weekdays.includes(weekday(date)) &&
      Math.floor((offset + weekday(start) - 1) / 7) % options.every === 0) result.push(date)
    if (options.frequency === 'monthly') {
      const year = Number(date.slice(0, 4)), month = Number(date.slice(5, 7))
      const last = Number(shiftDay(month === 12 ? (year + 1) + '-01-01' : date.slice(0, 5) + String(month + 1).padStart(2, '0') + '-01', -1).slice(8, 10))
      const match = options.monthAtEnd ? last : options.shortMonths ? Math.min(firstDay, last) : firstDay
      if (Number(date.slice(8, 10)) === match && (year * 12 + month - firstMonth) % options.every === 0) result.push(date)
    }
  }
  return result
})
</script>

<template>
  <div class="form-row">
    <div class="field"><span>{{ t('Rhythmus') }}</span>
      <OptionMenu v-model="rule.frequency" :label="t('Rhythmus')" :options="frequencies" />
    </div>
    <label v-if="rule.frequency !== 'none'" class="field">{{ rule.frequency === 'daily' ? t('Alle … Tage') : rule.frequency === 'weekly' ? t('Alle … Wochen') : t('Alle … Monate') }}<input v-model.number="rule.every" type="number" min="1" max="365" required></label>
    <label v-if="rule.frequency !== 'none'" class="field">{{ t('Enddatum') }}<input v-model="rule.end" type="date" :min="start ?? undefined"></label>
  </div>
  <fieldset v-if="rule.frequency === 'weekly'" class="recurrence-days">
    <legend>{{ t('Wochentage') }}</legend>
    <div class="actions">
      <label v-for="(day, index) in days" :key="day" class="recurrence-day"><input v-model="rule.weekdays" type="checkbox" :value="index + 1"><span>{{ t(day) }}</span></label>
    </div>
    <div class="actions recurrence-presets">
      <button class="secondary compact" type="button" @click="rule.weekdays = [1, 2, 3, 4, 5]">{{ t('Mo–Fr') }}</button>
      <button class="secondary compact" type="button" @click="rule.weekdays = [6, 7]">{{ t('Wochenende') }}</button>
    </div>
  </fieldset>
  <template v-if="rule.frequency === 'monthly'">
    <label class="inline-field"><input v-model="rule.monthAtEnd" type="checkbox"> {{ t('Immer am Monatsende') }}</label>
    <label v-if="!rule.monthAtEnd" class="inline-field"><input v-model="rule.shortMonths" type="checkbox"> {{ t('In kurzen Monaten auf den letzten Tag vorziehen') }}</label>
  </template>
  <div v-if="rule.frequency !== 'none'" class="recurrence-exceptions">
    <div class="actions">
      <label class="field">{{ t('Termin auslassen') }}<input v-model="skip" type="date" :min="minimumSkip" :max="rule.end || undefined" @keydown.enter.exact.prevent="addSkip"></label>
      <button class="icon-button secondary" type="button" :disabled="!skip || !minimumSkip || skip < minimumSkip || !!rule.end && skip > rule.end || rule.skipDates.length >= 60 || rule.skipDates.includes(skip)" :aria-label="t('Ausnahme hinzufügen')" @click="addSkip"><Plus :size="16" /></button>
    </div>
    <div v-if="rule.skipDates.length" class="actions recurrence-chips">
      <button v-for="date in rule.skipDates" :key="date" type="button" class="secondary compact action-button" :aria-label="t('Ausnahme entfernen: ') + dateLabel(date)" @click="rule.skipDates = rule.skipDates.filter(item => item !== date)">{{ dateLabel(date) }} <X :size="12" /></button>
    </div>
    <p v-if="preview.length" class="muted hint">{{ t('Terminvorschau ·') }} {{ preview.map(date => dateLabel(date)).join(' · ') }}</p>
  </div>
</template>
