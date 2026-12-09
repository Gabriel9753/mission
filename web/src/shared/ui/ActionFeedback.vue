<script setup lang="ts">
import { Undo2 } from '@lucide/vue'
import { t } from '../i18n/language'

defineProps<{ message: string; undoable?: boolean; busy?: boolean }>()
defineEmits<{ undo: [] }>()
</script>

<template>
  <div class="action-feedback">
    <p class="inline-feedback" role="status">{{ message }}</p>
    <button v-if="undoable" type="button" class="feedback-undo" :disabled="busy" @click="$emit('undo')">
      <Undo2 :size="14" aria-hidden="true" />{{ t('Rückgängig') }}
    </button>
  </div>
</template>
