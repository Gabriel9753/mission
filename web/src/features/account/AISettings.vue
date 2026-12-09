<script setup lang="ts">
import OptionMenu from '../../shared/ui/OptionMenu.vue'
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { Database, Download, RefreshCw, Save, Sparkles } from '@lucide/vue'
import { api } from '../../app/session'
import { t } from '../../shared/i18n/language'
import { useAction } from '../../shared/planner'
import { kindLabel, type SearchKind } from '../library/ideaLibrary'
import PasswordField from './PasswordField.vue'

type Provider = 'openrouter' | 'google' | 'openai' | 'ollama'
type Cloud = Exclude<Provider,'ollama'>
type Options = {
  keys: Partial<Record<Cloud,boolean>>
  summaryProvider: Provider
  embeddingProvider: Provider
  summaryModel: string
  embeddingModel: string
  ocr: boolean
  ollamaAvailable: boolean
}
type Model = { id: string; name: string }
type Count = { kind: SearchKind; total: number; ready: number; failed: number }
type Document = { kind: SearchKind; ref: string; title: string; state: 'ready' | 'failed' | 'waiting'; error: string }
type Index = { counts: Count[]; documents: Document[] }

const { busy, error, run } = useAction()
const options = ref<Options>()
const cloudProviders = [
  { id: 'openrouter', name: 'OpenRouter', keyLabel: 'OpenRouter-API-Schlüssel' },
  { id: 'google', name: 'Google AI Studio', keyLabel: 'Google-AI-Studio-API-Schlüssel' },
  { id: 'openai', name: 'OpenAI', keyLabel: 'OpenAI-API-Schlüssel' },
] as const
const providers = [...cloudProviders, { id: 'ollama', name: 'Ollama' }] as const
const summaryProvider = ref<Provider>('openrouter')
const embeddingProvider = ref<Provider>('openrouter')
const keyDraft = ref<Record<Cloud,string>>({ openrouter: '', google: '', openai: '' })
const removing = ref<Cloud[]>([])
const summary = ref('')
const embedding = ref('')
const ocr = ref(false)
const summaryModels = ref<Model[]>([])
const embeddingModels = ref<Model[]>([])
const summaryOptions = computed(() => modelOptions(summaryModels.value))
const embeddingOptions = computed(() => modelOptions(embeddingModels.value))
const summaryProviders = computed(() => providerOptions(summaryProvider.value))
const embeddingProviders = computed(() => providerOptions(embeddingProvider.value))
const loadingModels = ref(false)
const modelError = ref('')
const status = ref('')
const index = ref<Index>()
const indexError = ref('')
const filter = ref('')
const offset = ref(0)
const pending = computed(() => (index.value?.counts ?? []).reduce((sum,row) => sum + row.total - row.ready - row.failed, 0))
const failed = computed(() => (index.value?.counts ?? []).some(row => row.failed))
const active = computed(() => {
  const config = options.value
  return !!config?.embeddingModel && (config.embeddingProvider === 'ollama' ? config.ollamaAvailable : !!config.keys[config.embeddingProvider])
})
const indexSelectionChanged = computed(() => embeddingProvider.value !== options.value?.embeddingProvider ||
  embedding.value.trim() !== options.value?.embeddingModel)
const changed = computed(() => Object.values(keyDraft.value).some(key => !!key.trim()) || !!removing.value.length ||
  indexSelectionChanged.value || summaryProvider.value !== options.value?.summaryProvider ||
  summary.value.trim() !== options.value?.summaryModel || ocr.value !== options.value?.ocr)
const placeholders = {
  openrouter: ['anbieter/modell', 'anbieter/modell'],
  google: ['gemini-…', 'gemini-embedding-…'],
  openai: ['gpt-…', 'text-embedding-…'],
  ollama: ['modell:tag', 'modell:tag'],
}
const labels = { ready: 'Vektorisiert', waiting: 'Offen', failed: 'Fehlgeschlagen' }
const indexFilters = [
  { value: '', label: 'Alle Einträge' },
  ...Object.entries(labels).map(([value, label]) => ({ value, label })),
]

function modelOptions(models: Model[]) {
  return models.map(model => ({ value: model.id, label: model.name || model.id, literal: true }))
}

function providerOptions(current: Provider) {
  return providers.map(provider => ({
    value: provider.id, label: provider.name, literal: true,
    disabled: provider.id === 'ollama' && !options.value?.ollamaAvailable && current !== 'ollama',
  }))
}
let poll: ReturnType<typeof setInterval>
let indexVersion = 0

function apply(value: Options) {
  options.value = value
  summaryProvider.value = value.summaryProvider
  embeddingProvider.value = value.embeddingProvider
  summary.value = value.summaryModel
  embedding.value = value.embeddingModel
  ocr.value = value.ocr
  keyDraft.value = { openrouter: '', google: '', openai: '' }
  removing.value = []
}

function changeProvider(kind: 'summary' | 'embedding') {
  modelError.value = ''
  if (kind === 'summary') {
    summaryModels.value = []
    summary.value = summaryProvider.value === options.value?.summaryProvider ? options.value.summaryModel : ''
    ocr.value = summaryProvider.value === options.value?.summaryProvider && !!options.value.ocr
  } else {
    embeddingModels.value = []
    embedding.value = embeddingProvider.value === options.value?.embeddingProvider ? options.value.embeddingModel : ''
  }
}

async function loadIndex() {
  const version = ++indexVersion
  try {
    const info = await api<Index>('/account/ai/index?' + new URLSearchParams({ state: filter.value, offset: String(offset.value) }))
    if (version === indexVersion) { index.value = info; indexError.value = '' }
  } catch (cause) {
    if (version === indexVersion) indexError.value = (cause as Error).message
  }
}

function save() {
  void run(async () => {
    status.value = ''
    const keys: Partial<Record<Cloud,string>> = {}
    for (const { id } of cloudProviders) {
      if (removing.value.includes(id)) keys[id] = ''
      else if (keyDraft.value[id].trim()) keys[id] = keyDraft.value[id].trim()
    }
    apply(await api<Options>('/account/ai', {
      keys,
      summaryProvider: summaryProvider.value, embeddingProvider: embeddingProvider.value,
      summaryModel: summary.value, embeddingModel: embedding.value, ocr: ocr.value,
    }))
    status.value = 'Einstellungen gespeichert.'
    offset.value = 0
    await loadIndex()
  })
}

function toggleRemoval(provider: Cloud) {
  if (removing.value.includes(provider)) removing.value = removing.value.filter(id => id !== provider)
  else {
    keyDraft.value[provider] = ''
    removing.value = [...removing.value, provider]
  }
}

async function models(provider: Provider, kind: 'summary' | 'embedding') {
  const key = provider === 'ollama' ? '' : keyDraft.value[provider].trim()
  if (provider !== 'ollama' && removing.value.includes(provider)) throw new Error('Gib zuerst den API-Schlüssel für diesen Anbieter ein.')
  return key
    ? api<Model[]>('/account/ai/models', { provider, kind, key })
    : api<Model[]>('/account/ai/models?' + new URLSearchParams({kind, provider}))
}

async function catalog() {
  if (loadingModels.value) return
  loadingModels.value = true
  modelError.value = ''
  const chatProvider = summaryProvider.value, vectorProvider = embeddingProvider.value
  const [chat, vectors] = await Promise.allSettled([models(chatProvider,'summary'),models(vectorProvider,'embedding')])
  if (chatProvider === summaryProvider.value) {
    if (chat.status === 'fulfilled') summaryModels.value = chat.value ?? []
    else modelError.value = (chat.reason as Error).message
  }
  if (vectorProvider === embeddingProvider.value) {
    if (vectors.status === 'fulfilled') embeddingModels.value = vectors.value ?? []
    else if (!modelError.value) modelError.value = (vectors.reason as Error).message
  }
  loadingModels.value = false
}

function reindex(retry: boolean) {
  void run(async () => {
    await api('/account/ai/reindex', { retry })
    offset.value = 0
    status.value = retry ? 'Fehlgeschlagene Einträge werden erneut verarbeitet.' : 'Der Suchindex wird neu aufgebaut.'
    await loadIndex()
  })
}

watch(filter, () => { offset.value = 0; void loadIndex() })
onMounted(() => {
  void run(async () => {
    apply(await api<Options>('/account/ai'))
    await loadIndex()
  })
  poll = setInterval(() => { if (!document.hidden && !busy.value && active.value && pending.value) void loadIndex() }, 4000)
})
onUnmounted(() => { clearInterval(poll); indexVersion++ })
</script>

<template>
  <div class="knowledge-settings">
    <form class="panel account-section form ai-configuration" @submit.prevent="save()">
      <header class="account-section-title">
        <h2><Sparkles :size="17" aria-hidden="true" /> {{ t('KI-Anbieter') }}</h2>
        <p>{{ t('Abstracts, Notizen und Suchanfragen werden beim jeweils ausgewählten Anbieter verarbeitet.') }}</p>
      </header>
      <p v-if="error" class="notice" role="alert">{{ t(error) }}</p>
      <p v-if="status" class="inline-feedback" role="status">{{ t(status) }}</p>
      <template v-if="options">
        <div class="ai-model-pair">
          <fieldset class="ai-model-choice">
            <legend>{{ t('Abstracts') }}</legend>
            <div class="field"><span>{{ t('Anbieter für Abstracts') }}</span>
              <OptionMenu v-model="summaryProvider" :label="t('Anbieter für Abstracts')" :disabled="busy"
                          :options="summaryProviders" @change="changeProvider('summary')" />
            </div>
            <div class="field"><span>{{ t('Modell für Abstracts') }}</span>
              <OptionMenu v-model:text="summary" :label="t('Modell für Abstracts')" editable :maxlength="180"
                          :options="summaryOptions" :disabled="busy" :placeholder="placeholders[summaryProvider][0]" />
            </div>
            <label v-if="summaryProvider !== 'ollama'" class="inline-field ai-ocr"><input v-model="ocr" type="checkbox" :disabled="busy">{{ t('PDF-Scans an den Anbieter senden') }}</label>
          </fieldset>
          <fieldset class="ai-model-choice">
            <legend>{{ t('Embeddings') }}</legend>
            <div class="field"><span>{{ t('Anbieter für Embeddings') }}</span>
              <OptionMenu v-model="embeddingProvider" :label="t('Anbieter für Embeddings')" :disabled="busy"
                          :options="embeddingProviders" @change="changeProvider('embedding')" />
            </div>
            <div class="field"><span>{{ t('Embedding-Modell') }}</span>
              <OptionMenu v-model:text="embedding" :label="t('Embedding-Modell')" editable :maxlength="180"
                          :options="embeddingOptions" :disabled="busy" :placeholder="placeholders[embeddingProvider][1]" />
            </div>
            <p v-if="active && indexSelectionChanged" class="muted hint">{{ t('Beim Wechsel wird der Suchindex neu aufgebaut.') }}</p>
          </fieldset>
        </div>
        <p class="muted hint">{{ t('Ein leeres Modellfeld schaltet die jeweilige Funktion aus.') }}</p>
        <fieldset class="ai-key-fields">
          <legend>{{ t('API-Schlüssel') }}</legend>
          <div v-for="provider in cloudProviders" :key="provider.id" class="ai-key-row">
            <PasswordField v-model="keyDraft[provider.id]" :label="t(provider.keyLabel)" maxlength="512" autocomplete="new-password"
              :disabled="busy || removing.includes(provider.id)"
              :hint="removing.includes(provider.id) ? t('Wird beim Speichern entfernt.') : options.keys[provider.id] ? t('API-Schlüssel ist hinterlegt. Eingabe ersetzt ihn.') : undefined" />
            <button v-if="options.keys[provider.id]" class="button secondary compact" type="button" :disabled="busy"
                    :aria-label="(removing.includes(provider.id) ? t('Rückgängig') : t('Schlüssel entfernen')) + ' · ' + provider.name"
                    @click="toggleRemoval(provider.id)">{{ removing.includes(provider.id) ? t('Rückgängig') : t('Entfernen') }}</button>
          </div>
          <p v-if="!options.ollamaAvailable" class="muted hint">{{ t('Für Ollama hinterlegst du MISSION_OLLAMA_URL auf dem Mission-Server.') }}</p>
        </fieldset>
        <div class="actions">
          <button type="button" class="secondary compact action-button" :disabled="loadingModels || busy" @click="catalog"><Download :size="15" />{{ loadingModels ? t('Lädt …') : t('Modelllisten laden') }}</button>
          <span v-if="modelError" class="muted hint" role="status">{{ t(modelError) }}</span>
        </div>
        <div class="actions">
          <button class="primary action-button" :disabled="busy || !changed"><Save :size="16" />{{ t('Einstellungen speichern') }}</button>
        </div>
      </template>
    </form>
    <section class="panel account-section vector-index" aria-labelledby="vector-title">
      <header class="account-section-title">
        <h2 id="vector-title"><Database :size="17" aria-hidden="true" /> {{ t('Suchindex') }}</h2>
        <p v-if="active">{{ t('Neue und geänderte Einträge werden automatisch verarbeitet.') }}</p>
        <p v-else>{{ t('Wähle einen eingerichteten Anbieter und ein Embedding-Modell, um den Suchindex zu aktivieren.') }}</p>
      </header>
      <p v-if="indexError" class="notice" role="alert">{{ t(indexError) }}</p>
      <div v-if="index?.counts.length" class="index-counts">
        <div v-for="row in index.counts" :key="row.kind">
          <span>{{ kindLabel(row.kind) }}</span><strong>{{ row.ready }} / {{ row.total }}</strong>
          <progress :max="row.total" :value="row.ready" :aria-label="kindLabel(row.kind)"></progress>
          <small v-if="row.failed">{{ row.failed }} {{ t('fehlgeschlagen') }}</small>
        </div>
      </div>
      <div class="index-actions">
        <OptionMenu v-model="filter" :label="t('Indexstatus filtern')" :options="indexFilters" />
        <button type="button" class="secondary compact action-button" :disabled="busy" @click="loadIndex"><RefreshCw :size="15" />{{ t('Aktualisieren') }}</button>
        <button v-if="failed" type="button" class="secondary compact" :disabled="busy || !active" @click="reindex(true)">{{ t('Fehler erneut versuchen') }}</button>
        <button type="button" class="secondary compact" :disabled="busy || !active" @click="reindex(false)">{{ t('Alles neu vektorisieren') }}</button>
      </div>
      <ul v-if="index?.documents.length" class="rows index-documents">
        <li v-for="row in index.documents.slice(0,40)" :key="row.kind + row.ref">
          <span><strong>{{ row.title }}</strong><small class="muted">{{ kindLabel(row.kind) }}<template v-if="row.error"> · {{ t(row.error) }}</template></small></span>
          <span class="index-state" :data-index-state="row.state">{{ t(labels[row.state]) }}</span>
        </li>
      </ul>
      <p v-else-if="index" class="muted hint">{{ t('Keine Einträge mit diesem Status.') }}</p>
      <div class="actions" v-if="offset || (index?.documents.length ?? 0) > 40">
        <button type="button" class="secondary compact" :disabled="offset === 0" @click="offset -= 40; loadIndex()">{{ t('Zurück') }}</button>
        <button type="button" class="secondary compact" :disabled="(index?.documents.length ?? 0) <= 40" @click="offset += 40; loadIndex()">{{ t('Weiter') }}</button>
      </div>
    </section>
  </div>
</template>
