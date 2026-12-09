<script setup lang="ts">
import { computed } from 'vue'
import { dateLabel, timestamp, wallTime } from '../planner'
import { account } from '../../app/session'
import { t } from '../i18n/language'

const props = defineProps<{ value?: string | null; label?: string }>()
const local = computed(() => props.value ? wallTime(props.value, account.value?.timezone ?? 'Europe/Berlin') : '')
const detail = computed(() => props.value ? t(props.label ?? 'Hinzugefügt am ') + timestamp(props.value) : undefined)
</script>

<template>
  <time v-if="value" class="created-stamp" :datetime="value" :title="detail">
    <span class="sr-only">{{ detail }}</span>
    <span class="created-date" aria-hidden="true">{{ dateLabel(local.slice(0, 10), { day: '2-digit', month: '2-digit' }) }}</span>
    <span class="created-clock" aria-hidden="true">{{ local.slice(11, 16) }}</span>
  </time>
</template>

<style>
.created-stamp {
  position: relative;
  display: inline-grid;
  flex: none;
  color: var(--muted);
  font-size: .62rem;
  font-weight: 450;
  font-variant-numeric: tabular-nums;
  line-height: 1.16;
  white-space: nowrap;
}
.created-stamp > :is(.created-date, .created-clock) { grid-area: 1 / 1; }
.created-clock,
.creation-row:is(:hover, :focus-within) > .creation-heading > .created-stamp > .created-date,
.creation-row:is(:hover, :focus-within) > .team-task-content > .creation-heading > .created-stamp > .created-date {
  visibility: hidden;
}
.creation-row:is(:hover, :focus-within) > .creation-heading > .created-stamp > .created-clock,
.creation-row:is(:hover, :focus-within) > .team-task-content > .creation-heading > .created-stamp > .created-clock {
  visibility: visible;
}
</style>
