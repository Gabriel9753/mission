<script setup lang="ts">
import { ref, useId } from 'vue'
import { Eye, EyeOff } from '@lucide/vue'
import { t } from '../../shared/i18n/language'

defineOptions({ inheritAttrs: false })
defineProps<{ label: string; hint?: string }>()
const value = defineModel<string>({ required: true })
const visible = ref(false)
const id = useId()
</script>

<template>
  <div class="field">
    <label :for="id">{{ label }}</label>
    <div class="password-control">
      <input v-bind="$attrs" :id="id" v-model="value" :type="visible ? 'text' : 'password'" spellcheck="false" autocapitalize="none"
             :aria-describedby="hint ? id + '-hint' : undefined">
      <button type="button" class="icon-button" :aria-label="t('Passwort anzeigen')" :title="visible ? t('Passwort verbergen') : t('Passwort anzeigen')"
              :aria-pressed="visible" :aria-controls="id" @click="visible = !visible"><EyeOff v-if="visible" :size="17" /><Eye v-else :size="17" /></button>
    </div>
    <small v-if="hint" :id="id + '-hint'" class="muted hint">{{ hint }}</small>
  </div>
</template>
