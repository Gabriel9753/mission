<script setup lang="ts">
import OptionMenu from './OptionMenu.vue'
import { t } from '../i18n/language'

const color = defineModel<string>({ required: true })
const palette = Object.entries({
  green: 'Grün', teal: 'Petrol', cyan: 'Cyan', blue: 'Blau', indigo: 'Indigo', violet: 'Violett',
  pink: 'Pink', rose: 'Rosé', red: 'Rot', orange: 'Orange', amber: 'Bernstein', lime: 'Limette', slate: 'Schiefer',
}).map(([value, label]) => ({ value, label, color: value }))
</script>

<template>
  <div class="field color-field">
    <span>{{ t('Farbe') }}</span>
    <OptionMenu v-model="color" :label="t('Farbe')" :options="palette" palette />
  </div>
</template>
