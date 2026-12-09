<script setup lang="ts">
import { ref, useId } from 'vue'
import { Inbox } from '@lucide/vue'
import { editingSession } from '../../app/editingSession'
import { t } from '../../shared/i18n/language'
import CaptureForm from '../capture/CaptureForm.vue'
import CaptureStatus from '../capture/CaptureStatus.vue'
import FocusDock from './FocusDock.vue'

const { focusCapture } = editingSession()
const textId = useId()
const saved = ref(false)
</script>

<template>
  <FocusDock class="focus-capture-dock" :label="t('Schnellerfassung')" :active="!!focusCapture.trim()">
    <template #icon><Inbox :size="17" aria-hidden="true" /></template>
    <CaptureForm v-model:body="focusCapture" :text-id="textId" @saved="saved = true" @edit="saved = false" />
    <CaptureStatus :quiet="!saved" />
  </FocusDock>
</template>
