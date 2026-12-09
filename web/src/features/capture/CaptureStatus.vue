<script setup lang="ts">
import { Check, CloudOff, RefreshCw } from '@lucide/vue'
import { RouterLink } from 'vue-router'
import { captureDelivery, captureOnline, captureOwner, captureSyncError, pendingCaptures, syncingCaptures, syncCaptures } from './captureQueue'
import { t } from '../../shared/i18n/language'

defineProps<{ quiet?: boolean; destination?: boolean }>()
</script>

<template>
  <div v-if="captureOwner && pendingCaptures.length" class="capture-sync">
    <div class="capture-sync-row">
      <span class="capture-sync-icon"><CloudOff :size="17" aria-hidden="true" /></span>
      <div role="status" class="capture-sync-copy">
        <strong>{{ syncingCaptures && captureOnline ? t('Wird übertragen …') : t('Auf diesem Gerät vorgemerkt') }}</strong>
        <span>{{ pendingCaptures.length === 1 ? t('Ein Eintrag wartet auf Übertragung.') : pendingCaptures.length + ' ' + t('Einträge warten auf Übertragung.') }}</span>
      </div>
      <button v-if="captureOnline && !syncingCaptures" type="button" class="icon-button secondary" :title="t('Jetzt übertragen')" :aria-label="t('Jetzt übertragen')" @click="syncCaptures"><RefreshCw :size="16" /></button>
    </div>
    <p v-if="captureSyncError" class="capture-input-error" role="alert">{{ t(captureSyncError) }}</p>
    <details class="capture-pending">
      <summary>{{ t('Vorgemerkte Einträge') }}</summary>
      <ul><li v-for="entry in pendingCaptures" :key="entry.key">{{ entry.body || entry.source }}</li></ul>
    </details>
  </div>
  <div v-else-if="captureDelivery && !quiet" class="capture-delivered">
    <span role="status"><Check :size="16" aria-hidden="true" />{{ captureDelivery.kind === 'idea' ? t('Idee festgehalten.') : t('Aufgabe in der Inbox erstellt.') }}</span>
    <RouterLink v-if="destination" :to="{ name: captureDelivery.kind === 'idea' ? 'ideas' : 'inbox', query: { collection: captureDelivery.collectionId } }">{{ captureDelivery.kind === 'idea' ? t('Zu den Ideen') : t('Zur Inbox') }}</RouterLink>
  </div>
  <p v-else-if="!captureOnline && captureOwner && !quiet" class="capture-offline"><CloudOff :size="16" aria-hidden="true" />{{ t('Offline. Neue Einträge werden auf diesem Gerät vorgemerkt.') }}</p>
</template>
