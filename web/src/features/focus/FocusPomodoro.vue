<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { Coffee, Minus, Plus, Timer, Volume2 } from '@lucide/vue'
import { t } from '../../shared/i18n/language'
import type { PomodoroSettings, PomodoroSound, PomodoroState } from '../../shared/planner'
import OptionMenu from '../../shared/ui/OptionMenu.vue'
import FocusDock from './FocusDock.vue'

const props = defineProps<{ state?: PomodoroState; busy: boolean; loading: boolean }>()
const emit = defineEmits<{ enable: [enabled: boolean]; save: [settings: PomodoroSettings]; preview: [sound: PomodoroSound] }>()
const minutes = reactive<{ workMinutes: number | ''; breakMinutes: number | '' }>({
  workMinutes: props.state?.workMinutes ?? 25,
  breakMinutes: props.state?.breakMinutes ?? 5,
})
const fields = [
  { key: 'workMinutes', label: 'Arbeit', accessibleLabel: 'Arbeitszeit in Minuten', icon: Timer, max: 180 },
  { key: 'breakMinutes', label: 'Pause', accessibleLabel: 'Pausenzeit in Minuten', icon: Coffee, max: 60 },
] as const
const sound = ref<PomodoroSound>(props.state?.sound ?? 'soft')
const sounds = [
  { value: 'soft', label: 'Sanfter Signalton' },
  { value: 'bell', label: 'Glocke' },
  { value: 'wood', label: 'Holzklopfen' },
  { value: 'glass', label: 'Glasperlen' },
  { value: 'chord', label: 'Warmer Akkord' },
  { value: 'off', label: 'Aus' },
] as const
const changed = computed(() => props.state &&
  (minutes.workMinutes !== props.state.workMinutes || minutes.breakMinutes !== props.state.breakMinutes || sound.value !== props.state.sound))

watch(() => props.state?.workMinutes, value => { if (value !== undefined) minutes.workMinutes = value })
watch(() => props.state?.breakMinutes, value => { if (value !== undefined) minutes.breakMinutes = value })
watch(() => props.state?.sound, value => { if (value !== undefined) sound.value = value })

function adjust(field: (typeof fields)[number], amount: number) {
  minutes[field.key] = Math.min(field.max, Math.max(1, Math.round(Number(minutes[field.key])) + amount))
}

function save() {
  const { workMinutes, breakMinutes } = minutes
  if (!props.busy && changed.value && workMinutes !== '' && breakMinutes !== '') {
    emit('save', { workMinutes, breakMinutes, sound: sound.value })
  }
}
</script>

<template>
  <FocusDock class="focus-pomodoro-dock" label="Pomodoro" :active="state?.enabled">
    <template #icon><Timer :size="17" aria-hidden="true" /></template>
    <template #header-actions>
      <button v-if="state" type="button" class="pomodoro-switch" role="switch" :aria-checked="state.enabled" :aria-label="t('Pomodoro aktivieren')"
              :title="t(state.enabled ? 'Pomodoro deaktivieren' : 'Pomodoro aktivieren')" :disabled="busy" @click="emit('enable', !state.enabled)">
        <span class="pomodoro-switch-track" aria-hidden="true"></span>
      </button>
    </template>
    <p v-if="!state" class="pomodoro-empty">{{ t(loading ? 'Lädt …' : 'Pomodoro lässt sich für eine offene Aufgabe im Fokus aktivieren.') }}</p>
    <form v-else class="pomodoro-settings" @submit.prevent="save">
      <div class="pomodoro-settings-time">
        <div v-for="field in fields" :key="field.key" class="pomodoro-duration" role="group" :aria-label="t(field.label)">
          <span class="pomodoro-duration-label"><component :is="field.icon" :size="14" aria-hidden="true" />{{ t(field.label) }}</span>
          <div class="pomodoro-minutes">
            <button type="button" class="icon-button" :aria-label="t(field.label) + ' · ' + t('Eine Minute kürzer')" :disabled="busy || Number(minutes[field.key]) <= 1" @click="adjust(field, -1)"><Minus :size="14" /></button>
            <div class="pomodoro-duration-value">
              <input v-model.number="minutes[field.key]" type="number" inputmode="numeric" min="1" :max="field.max" step="1" required :disabled="busy" :aria-label="t(field.accessibleLabel)">
              <small aria-hidden="true">min</small>
            </div>
            <button type="button" class="icon-button" :aria-label="t(field.label) + ' · ' + t('Eine Minute länger')" :disabled="busy || Number(minutes[field.key]) >= field.max" @click="adjust(field, 1)"><Plus :size="14" /></button>
          </div>
        </div>
      </div>
      <div class="field"><span>{{ t('Signalton') }}</span>
        <div class="pomodoro-sound">
          <OptionMenu v-model="sound" :label="t('Signalton')" :options="sounds" :disabled="busy" />
          <button type="button" class="secondary icon-button" :title="t('Signalton abspielen')" :aria-label="t('Signalton abspielen')"
                  :disabled="sound === 'off' || busy" @click="emit('preview', sound)"><Volume2 :size="16" /></button>
        </div>
      </div>
      <footer class="pomodoro-settings-footer">
        <small v-if="state.phase">{{ t('Dauern gelten ab der nächsten Phase.') }}</small>
        <button type="submit" class="primary compact" :disabled="busy || !changed">{{ t('Speichern') }}</button>
      </footer>
    </form>
  </FocusDock>
</template>
