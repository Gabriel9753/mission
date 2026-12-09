<script setup lang="ts">
import OptionMenu from '../../shared/ui/OptionMenu.vue'
import { t } from '../../shared/i18n/language'
import { onBeforeUnmount, ref } from 'vue'
import { AudioLines, Pause, Play } from '@lucide/vue'
import { account, api, type Account } from '../../app/session'
import { FocusAudio, stationGroups } from './focusAudio'
import FocusDock from './FocusDock.vue'

const stationOptions = stationGroups.flatMap(group => group.stations.map(item => ({
  value: item.id, label: item.label, group: group.label,
})))
const station = ref(account.value?.focusStation ?? 'lofi-dusk')
const volume = ref(account.value?.focusVolume ?? 25)
const playing = ref(false)
const loading = ref(false)
const error = ref('')
const audio = new FocusAudio()
let delayed: ReturnType<typeof setTimeout>
let dirty = false
let prefs = Promise.resolve()
let playbackVersion = 0

function save() {
  clearTimeout(delayed)
  if (!dirty) return
  dirty = false
  const username = account.value?.username
  const data = { focusStation: station.value, focusVolume: volume.value }
  prefs = prefs.then(async () => {
    if (!username || account.value?.username !== username) return
    const next = await api<Account>('/preferences', data)
    if (account.value?.username === username) {
      account.value = { ...account.value, focusStation: next.focusStation, focusVolume: next.focusVolume }
    }
  }).catch(() => { error.value = 'Die Audioeinstellungen konnten nicht gespeichert werden.' })
}

async function play() {
  const version = ++playbackVersion
  loading.value = true
  playing.value = false
  error.value = ''
  const failed = () => {
    if (version !== playbackVersion) return
    stop()
    error.value = 'Audio konnte im Browser nicht gestartet werden.'
  }
  try {
    await audio.play(station.value, volume.value, failed)
    if (version !== playbackVersion) return
    loading.value = false
    playing.value = true
  } catch {
    failed()
  }
}

function stop() {
  playbackVersion++
  loading.value = false
  playing.value = false
  audio.silence()
}

function toggle() {
  if (playing.value || loading.value) stop()
  else void play()
}

function selectStation() {
  dirty = true
  save()
  if (playing.value || loading.value) void play()
}

function changeVolume() {
  audio.setVolume(volume.value)
  dirty = true
  clearTimeout(delayed)
  delayed = setTimeout(save, 350)
}

onBeforeUnmount(() => { save(); stop(); audio.close() })
</script>

<template>
  <FocusDock label="Audio" :active="playing">
    <template #icon><AudioLines :size="17" /></template>
    <div class="radio-station">
      <OptionMenu v-model="station" :label="t('Sender')" :options="stationOptions" @change="selectStation" />
      <button :class="['icon-button', playing || loading ? 'secondary' : 'primary']" type="button"
              :aria-label="t(playing || loading ? 'Radio stoppen' : 'Radio abspielen')" :title="t(playing || loading ? 'Radio stoppen' : 'Radio abspielen')"
              @click="toggle"><Pause v-if="playing || loading" :size="17" /><Play v-else :size="17" /></button>
    </div>
    <label class="radio-volume"><span>{{ t('Lautstärke') }}</span><input v-model.number="volume" type="range" min="0" max="100" :aria-valuetext="volume + ' %'" @input="changeVolume"><small>{{ volume }} %</small></label>
    <small v-if="loading || error" class="muted" role="status">{{ t(error || 'Lädt …') }}</small>
  </FocusDock>
</template>
