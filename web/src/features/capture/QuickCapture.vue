<script setup lang="ts">
import { computed, ref } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { ClipboardPaste, ArrowLeft, ArrowUpRight, Download, Smartphone } from '@lucide/vue'
import { afterLogin } from '../../app/navigation'
import { installPrompt } from './captureInstall'
import { captureOwner, captureOnline, captureDelivery, captureSessionKnown } from './captureQueue'
import { webLink, editQuickDraft, quickDraft, sharedDraft, shareError } from './captureText'
import { t } from '../../shared/i18n/language'
import CaptureForm from './CaptureForm.vue'
import CaptureStatus from './CaptureStatus.vue'
import SharedIdeaCapture from './SharedIdeaCapture.vue'

const route = useRoute()
const router = useRouter()
const returnTo = computed(() => afterLogin(router, route.query.zurueck, false))
const ideaOnly = computed(() => route.query.typ === 'idee')
const secure = window.isSecureContext
const standalone = matchMedia('(display-mode: standalone)').matches || !!(navigator as Navigator & { standalone?: boolean }).standalone
const justInstalled = ref(false)
const shareComplete = ref(false)

const canPaste = !!navigator.clipboard?.readText
async function pasteLink() {
  try {
    const link = webLink((await navigator.clipboard.readText()).trim())
    if (quickDraft.body || quickDraft.source || sharedDraft.value) return
    if (!link) {
      shareError.value = 'Kopiere zuerst einen Weblink.'
      return
    }
    shareError.value = ''
    quickDraft.source = link.href
    sharedDraft.value = true
  } catch {
    shareError.value = 'Füge den Link direkt ins Textfeld ein.'
  }
}

async function install() {
  const prompt = installPrompt.value
  if (!prompt) return
  installPrompt.value = undefined
  try { justInstalled.value = (await prompt.prompt()).outcome === 'accepted' } catch { /* The browser menu remains available. */ }
}

function edit() {
  editQuickDraft()
  captureDelivery.value = undefined
  shareError.value = ''
}
function sharedSaved() {
  shareComplete.value = true
  quickDraft.body = ''
  quickDraft.source = ''
  editQuickDraft()
}
</script>

<template>
  <div class="quick-capture-page">
    <header class="quick-capture-header">
      <RouterLink class="brand" :to="{ name: 'home' }">
        <span class="brand-mark" aria-hidden="true"><ArrowUpRight :size="20" :stroke-width="2.6" /></span>Mission
      </RouterLink>
      <RouterLink class="button secondary action-button" :to="returnTo"><ArrowLeft :size="16" />{{ route.query.zurueck ? t('Zurück') : t('Heute') }}</RouterLink>
    </header>
    <section class="quick-capture-body" aria-labelledby="quick-capture-title">
      <h1 id="quick-capture-title">{{ t(ideaOnly ? 'Neue Idee' : 'Gedanke festhalten') }}</h1>
      <p v-if="shareError" class="notice" role="alert">{{ t(shareError) }}</p>
      <template v-if="sharedDraft">
        <SharedIdeaCapture v-if="captureOwner" :key="captureOwner" :owner="captureOwner" @saved="sharedSaved" @edit="edit" />
        <p v-else-if="!captureSessionKnown" class="muted" role="status">{{ t('Lädt …') }}</p>
      </template>
      <CaptureForm v-else-if="!shareComplete" v-model:body="quickDraft.body" v-model:source="quickDraft.source" text-id="capture-body" autofocus :idea-only="ideaOnly" @edit="edit" @saved="editQuickDraft" />
      <button v-if="canPaste && !sharedDraft && !shareComplete && !quickDraft.body && !quickDraft.source" type="button"
              class="action-button secondary" @click="pasteLink"><ClipboardPaste :size="17" />{{ t('Kopierten Link als Idee speichern') }}</button>
      <CaptureStatus destination />
      <div v-if="!captureOwner && captureSessionKnown" class="capture-auth">
        <p class="muted">{{ captureOnline ? t('Melde dich an, um etwas in Mission zu speichern.') : t('Melde dich einmal online an, um offline zu erfassen.') }}</p>
        <RouterLink v-if="captureOnline" class="button secondary" :to="{ name: 'login', query: { weiter: route.fullPath } }">{{ t('Anmelden') }}</RouterLink>
      </div>
      <div v-if="!standalone && !justInstalled" class="capture-install">
        <button v-if="installPrompt" type="button" class="icon-button action-button" @click="install"><Download :size="16" />{{ t('App installieren') }}</button>
        <details v-else>
          <summary><Smartphone :size="16" aria-hidden="true" />{{ t('Zum Startbildschirm') }}</summary>
          <p>{{ secure
            ? t('Wähle im Browsermenü „App installieren“ oder im Teilen-Menü „Zum Home-Bildschirm“. Das App-Symbol öffnet direkt dieses Feld.')
            : t('Öffne Mission über seine HTTPS-Adresse, um die App im Heimnetz zu installieren.') }}</p>
        </details>
      </div>
    </section>
  </div>
</template>
