<script setup lang="ts">
import OptionMenu from '../../shared/ui/OptionMenu.vue'
import { t } from '../../shared/i18n/language'
import { computed, defineAsyncComponent, nextTick, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { Paperclip, Camera, Check, CircleCheck, Coffee, Database, FolderInput, LockKeyhole, Mail, Monitor, Moon, Settings2, ShieldCheck, Sparkles, Sun, UserRound } from '@lucide/vue'
import { account, api, type Account } from '../../app/session'
import { useAction } from '../../shared/planner'
import { focusModulePreferences } from '../../shared/focusModules'
import { loadShareCollections } from '../capture/shareCollections'
import AccountData from './AccountData.vue'
import AISettings from './AISettings.vue'
import AccountAvatar from './AccountAvatar.vue'
import PasswordField from './PasswordField.vue'
import FileManager from './FileManager.vue'
import FocusModuleSettings from './FocusModuleSettings.vue'
const AdminAccounts = defineAsyncComponent(() => import('./AdminAccounts.vue'))

const router = useRouter()
const route = useRoute()
const tabs = [
  { key: 'profile', label: 'Profil', icon: UserRound },
  { key: 'security', label: 'Sicherheit', icon: LockKeyhole },
  { key: 'settings', label: 'Einstellungen', icon: Settings2 },
  { key: 'ai', label: 'KI und Suche', icon: Sparkles },
  { key: 'files', label: 'Dateien', icon: Paperclip },
  { key: 'data', label: 'Daten', icon: Database },
  { key: 'admin', label: 'Verwaltung', icon: ShieldCheck },
] as const
const visibleTabs = computed(() => tabs.filter(item => item.key !== 'admin' || account.value?.admin))
const tab = computed(() => visibleTabs.value.find(item => item.key === route.query.tab)?.key ?? 'profile')
const tabNav = ref<HTMLElement>()
const schemes = [
  { value: 'dark', label: 'Dunkel', icon: Moon }, { value: 'light', label: 'Hell', icon: Sun },
  { value: 'sepia', label: 'Sepia', icon: Coffee }, { value: 'system', label: 'System', icon: Monitor },
] as const
const palettes = [
  { value: 'mint', label: 'Minze' }, { value: 'amber', label: 'Bernstein' }, { value: 'lavender', label: 'Lavendel' }, { value: 'ocean', label: 'Ozean' },
  { value: 'rose', label: 'Rosé' }, { value: 'pine', label: 'Tanne' }, { value: 'indigo', label: 'Indigo' }, { value: 'copper', label: 'Kupfer' },
] as const
const fonts = [{ value: 'inter', label: 'Inter' }, { value: 'mono', label: 'Monospace' }, { value: 'serif', label: 'Serif' },
  { value: 'atkinson', label: 'Atkinson', name: 'Atkinson Hyperlegible Next' }] as const
const mailAvailable = ref(false)
const mailError = ref('')
const username = ref(account.value?.username ?? '')
const displayName = ref(account.value?.displayName ?? '')
const email = ref(account.value?.pendingEmail ?? account.value?.email ?? '')
const timezone = ref(account.value?.timezone ?? 'Europe/Berlin')
const theme = ref(account.value?.theme ?? 'dark')
const language = ref(account.value?.language ?? 'de')
const palette = ref(account.value?.palette ?? 'mint')
const font = ref(account.value?.font ?? 'inter')
const mergeMinutes = ref<number>()
const savedMinutes = ref<number>()
const minimum = ref<number>()
const savedMinimum = ref<number>()
const tree = ref(account.value?.focusTree ?? true)
const focusModules = ref(focusModulePreferences(account.value?.focusModules))
const confirmIdeaDelete = ref(account.value?.skipIdeaDeleteConfirm !== true)
const shareCollection = ref(account.value?.shareCollectionId ?? 0)
const shareCollections = ref<Awaited<ReturnType<typeof loadShareCollections>>>()
const shareCollectionsError = ref(false)
const shareOptions = computed(() => [
  { value: 0, label: 'Beim Teilen nachfragen' },
  ...(shareCollections.value ?? []).filter(collection => !collection.archived || collection.id === account.value?.shareCollectionId)
    .map(collection => ({
      value: collection.id,
      label: collection.archived ? collection.title + ' · ' + t('Archiviert') : collection.title,
      literal: true,
    })),
])
const deviceZone = Intl.DateTimeFormat().resolvedOptions().timeZone
const languages = [
  { value: 'de', label: 'Deutsch', literal: true },
  { value: 'en', label: 'English', literal: true },
] as const
const timezones = [...new Set([deviceZone, 'Europe/Berlin', 'Europe/Vienna', 'Europe/Zurich', 'UTC'])]
  .map(zone => ({ value: zone, label: zone, literal: true }))
const avatarInput = ref<HTMLInputElement>()
const currentPassword = ref('')
const newPassword = ref('')
const repeatPassword = ref('')
const mailPassword = ref('')
const message = ref('')
const { busy, error, run } = useAction()
const emailAction = useAction()
const mailStatus = ref('')
const profileChanged = computed(() => username.value !== account.value?.username || displayName.value !== account.value?.displayName)
const focusModulesChanged = computed(() => {
  const current = focusModulePreferences(account.value?.focusModules)
  return focusModules.value.some((module, index) => module.id !== current[index]?.id || module.visible !== current[index]?.visible)
})
const ideaConfirmationChanged = computed(() => confirmIdeaDelete.value === (account.value?.skipIdeaDeleteConfirm === true))
const shareCollectionChanged = computed(() => shareCollection.value !== (account.value?.shareCollectionId ?? 0))
const settingsChanged = computed(() => {
  const current = account.value
  return current && (current.theme !== theme.value || current.palette !== palette.value || current.font !== font.value ||
    current.language !== language.value || current.timezone !== timezone.value || current.focusTree !== tree.value ||
    mergeMinutes.value !== savedMinutes.value || minimum.value !== savedMinimum.value || focusModulesChanged.value || ideaConfirmationChanged.value || shareCollectionChanged.value)
})

function action(work: () => Promise<unknown>, success: string) {
  message.value = ''
  void run(async () => { await work(); message.value = success })
}
function selectTab(value: typeof tab.value) {
  if (busy.value || emailAction.busy.value) return
  void router.push({ name: 'account', query: value === 'profile' ? {} : { tab: value } })
}
function revealTab() {
  const nav = tabNav.value
  const button = nav?.querySelector<HTMLElement>('[aria-current=page]')
  if (!nav || !button || nav.scrollWidth <= nav.clientWidth) return
  const left = button.getBoundingClientRect().left - nav.getBoundingClientRect().left
  if (left < 0) nav.scrollLeft += left
  else if (left + button.offsetWidth > nav.clientWidth) nav.scrollLeft += left + button.offsetWidth - nav.clientWidth
}
watch(tab, value => {
  void nextTick(revealTab)
  message.value = ''
  error.value = ''
  if (value === 'profile') {
    username.value = account.value?.username ?? ''
    displayName.value = account.value?.displayName ?? ''
  }
})
async function refreshShareCollections(owner: string, signal?: AbortSignal) {
  shareCollectionsError.value = false
  try {
    shareCollections.value = await loadShareCollections(owner, signal)
  } catch {
    if (!signal?.aborted) shareCollectionsError.value = true
  }
}
watch(() => tab.value === 'settings' ? account.value?.captureKey : undefined, (owner, _, cleanup) => {
  if (!owner) return
  const request = new AbortController()
  cleanup(() => request.abort())
  if (savedMinutes.value === undefined) {
    void api<{ minutes: number; minimum: number }>('/log/settings', undefined, request.signal).then(result => {
      mergeMinutes.value = savedMinutes.value = result.minutes
      minimum.value = savedMinimum.value = result.minimum
    }).catch(cause => { if (!request.signal.aborted) error.value = cause.message })
  }
  void refreshShareCollections(owner, request.signal)
}, { immediate: true })
function saveProfile() {
  action(async () => {
    account.value = await api<Account>('/account/profile', { username: username.value, displayName: displayName.value })
    username.value = account.value.username
    displayName.value = account.value.displayName
  }, 'Profil gespeichert.')
}
function savePreferences() {
  action(async () => {
    if (mergeMinutes.value !== savedMinutes.value || minimum.value !== savedMinimum.value) {
      const minutes = mergeMinutes.value
      const threshold = minimum.value
      await api('/log/settings', { minutes, minimum: threshold })
      savedMinimum.value = threshold
      savedMinutes.value = minutes
    }
    account.value = await api<Account>('/preferences', {
      timezone: timezone.value, theme: theme.value, language: language.value, palette: palette.value,
      font: font.value, focusTree: tree.value, focusModules: focusModulesChanged.value ? focusModules.value : undefined,
      skipIdeaDeleteConfirm: ideaConfirmationChanged.value ? !confirmIdeaDelete.value : undefined,
      shareCollectionId: shareCollectionChanged.value ? shareCollection.value : undefined,
    })
    timezone.value = account.value.timezone
  }, 'Einstellungen gespeichert.')
}
function avatar(file?: File) {
  action(async () => {
    if (file && file.size > 2 * 1024 * 1024) throw new Error('Wähle ein PNG- oder JPEG-Bild mit höchstens 2 MB.')
    const image = file ? await new Promise<string>((resolve, reject) => {
      const reader = new FileReader()
      reader.onload = () => resolve(String(reader.result).split(',')[1] ?? '')
      reader.onerror = () => reject(new Error('Das Bild konnte nicht gelesen werden.'))
      reader.readAsDataURL(file)
    }) : ''
    account.value = await api<Account>('/account/avatar', { image })
  }, file ? 'Profilbild gespeichert.' : 'Profilbild entfernt.')
}
function upload(event: Event) {
  const input = event.target as HTMLInputElement
  if (input.files?.[0]) avatar(input.files[0])
  input.value = ''
}
function changePassword() {
  action(async () => {
    if (newPassword.value !== repeatPassword.value) throw new Error('Die neuen Passwörter stimmen nicht überein.')
    await api('/account/password', { current: currentPassword.value, password: newPassword.value })
    currentPassword.value = newPassword.value = repeatPassword.value = ''
  }, 'Passwort geändert. Andere Sitzungen wurden beendet.')
}
function linkEmail(remove = false) {
  mailStatus.value = ''
  void emailAction.run(async () => {
    account.value = await api<Account>('/account/email', { email: email.value, password: mailPassword.value, remove })
    mailPassword.value = ''
    if (remove) email.value = ''
    mailStatus.value = remove ? 'Adresse entfernt.' : account.value.pendingEmail ? 'Bestätigungslink an den Mailserver übergeben.' : 'Diese Adresse ist bereits bestätigt.'
  })
}
function reminder(event: Event) {
  const input = event.target as HTMLInputElement
  const enabled = input.checked
  input.checked = account.value?.weeklyReminder ?? false
  mailStatus.value = ''
  void emailAction.run(async () => {
    account.value = await api<Account>('/account/reminder', { enabled })
    mailStatus.value = enabled ? 'Die erste Erinnerung ist in einer Woche fällig.' : 'Wochenmail ausgeschaltet.'
  })
}

onMounted(async () => {
  revealTab()
  try { mailAvailable.value = (await api<{available: boolean}>('/account/mail')).available }
  catch { mailError.value = 'Der Status des Mailversands konnte nicht geladen werden.' }
})
</script>

<template>
  <div v-if="account" class="account-page">
    <div class="page-heading product-heading"><h1>{{ t('Dein Konto') }}</h1></div>
    <div class="panel account-hero">
      <AccountAvatar class="profile-avatar" :username="account.username" :name="account.displayName" :version="account.avatarVersion" />
      <div><h2>{{ account.displayName || account.username }}</h2><span v-if="account.displayName" class="muted">@{{ account.username }}</span></div>
      <span v-if="account.admin" class="account-role"><ShieldCheck :size="15" /> Admin</span>
    </div>
    <nav ref="tabNav" class="account-tabs" :aria-label="t('Kontobereiche')">
      <button v-for="item in visibleTabs" :key="item.key" type="button" :aria-current="tab === item.key ? 'page' : undefined"
        @click="selectTab(item.key)"><component :is="item.icon" :size="16" />{{ t(item.label) }}</button>
    </nav>

    <template v-if="tab === 'profile'">
      <form class="panel account-section" @submit.prevent="saveProfile">
        <div class="account-section-title"><h2>{{ t('Profil') }}</h2><p>{{ t('Anzeigename und Benutzername für die Anmeldung') }}</p></div>
        <div class="form-row">
          <label class="field">{{ t('Anzeigename') }}<input v-model="displayName" maxlength="80" autocomplete="name"></label>
          <label class="field">{{ t('Benutzername') }}<input v-model="username" required minlength="3" maxlength="32" autocomplete="username" autocapitalize="none"></label>
        </div>
        <div class="actions"><button class="primary" :disabled="busy || !profileChanged">{{ t('Profil speichern') }}</button></div>
      </form>
      <section class="panel account-section">
        <div class="account-section-title"><h2>{{ t('Profilbild') }}</h2><p>{{ t('PNG oder JPEG, bis zu 2 MB') }}</p></div>
        <div class="actions">
          <input ref="avatarInput" type="file" hidden accept="image/png,image/jpeg" @change="upload">
          <button class="secondary action-button" :disabled="busy" @click="avatarInput?.click()"><Camera :size="16" /> {{ t('Bild hochladen') }}</button>
          <button v-if="account.avatarVersion" class="delete-link" :disabled="busy" @click="avatar()">{{ t('Bild entfernen') }}</button>
        </div>
      </section>
    </template>

    <template v-if="tab === 'security'">
      <form class="panel account-section" @submit.prevent="changePassword">
        <div class="account-section-title"><h2>{{ t('Passwort ändern') }}</h2></div>
        <PasswordField v-model="currentPassword" :label="t('Aktuelles Passwort')" autocomplete="current-password" required maxlength="1024" />
        <div class="form-row">
          <PasswordField v-model="newPassword" :label="t('Neues Passwort')" autocomplete="new-password" required maxlength="1024" />
          <PasswordField v-model="repeatPassword" :label="t('Passwort wiederholen')" autocomplete="new-password" required maxlength="1024" />
        </div>
        <div class="actions"><button class="primary" :disabled="busy">{{ t('Passwort ändern') }}</button></div>
      </form>
      <section class="panel account-section">
        <div class="account-section-title"><h2>{{ t('E-Mail und Wochenmail') }}</h2><p>{{ t('Eine bestätigte Adresse ermöglicht das Zurücksetzen des Passworts.') }}</p></div>
        <div v-if="account.email" class="account-verified"><CircleCheck :size="16" /> {{ account.email }} <span class="muted">{{ t('Bestätigt') }}</span></div>
        <p v-if="account.pendingEmail" class="muted hint">{{ t('Bestätigung ausstehend für') }} {{ account.pendingEmail }}</p>
        <form v-if="mailAvailable || account.email || account.pendingEmail" class="account-section-fields" @submit.prevent="linkEmail()">
          <div class="form-row">
            <label class="field">{{ t('E-Mail-Adresse') }}<input v-model="email" type="email" autocomplete="email" required maxlength="254" :disabled="!mailAvailable"></label>
            <PasswordField v-model="mailPassword" :label="t('Aktuelles Passwort')" autocomplete="current-password" maxlength="1024" required />
          </div>
          <div class="actions">
            <button class="secondary action-button" :disabled="emailAction.busy.value || !mailAvailable"><Mail :size="16" /> {{ t('Bestätigungslink senden') }}</button>
            <button v-if="account.email || account.pendingEmail" type="button" class="delete-link" :disabled="emailAction.busy.value || !mailPassword" @click="linkEmail(true)">{{ t('Adresse entfernen') }}</button>
          </div>
        </form>
        <p v-if="!mailAvailable" class="muted hint">{{ t(mailError || 'Mailversand ist für diese Instanz noch nicht eingerichtet.') }}</p>
        <label class="inline-field"><input type="checkbox" :checked="account.weeklyReminder" :disabled="emailAction.busy.value || (!mailAvailable || !account.email) && !account.weeklyReminder" @change="reminder"> {{ t('Wöchentlich an den Rückblick erinnern') }}</label>
        <p v-if="emailAction.error.value" class="notice" role="alert">{{ t(emailAction.error.value) }}</p>
        <p v-if="mailStatus" class="muted hint" role="status">{{ t(mailStatus) }}</p>
      </section>
    </template>

    <form v-if="tab === 'settings'" class="panel account-section preferences" @submit.prevent="savePreferences">
      <div class="account-section-title"><h2>{{ t('Darstellung') }}</h2></div>
      <fieldset class="preference-group"><legend>{{ t('Farbmodus') }}</legend><div class="choice-grid">
        <label v-for="item in schemes" :key="item.value" class="choice"><input v-model="theme" type="radio" name="theme" :value="item.value"><component :is="item.icon" :size="17" />{{ t(item.label) }}</label>
      </div></fieldset>
      <fieldset class="preference-group"><legend>{{ t('Farbpalette') }}</legend><div class="choice-grid palette-grid">
        <label v-for="item in palettes" :key="item.value" class="choice"><input v-model="palette" type="radio" name="palette" :value="item.value"><span class="palette-swatch" :data-palette="item.value" aria-hidden="true"><Check v-if="palette === item.value" :size="12" :stroke-width="3" /></span>{{ t(item.label) }}</label>
      </div></fieldset>
      <fieldset class="preference-group"><legend>{{ t('Schrift') }}</legend><div class="choice-grid">
        <label v-for="item in fonts" :key="item.value" class="choice font-choice" :data-font="item.value" :title="'name' in item ? item.name : undefined"><input v-model="font" type="radio" name="font" :value="item.value">{{ item.label }}</label>
      </div></fieldset>
      <div class="account-section-title preference-divider"><h2>{{ t('Sprache und Planung') }}</h2></div>
      <div class="form-row">
        <div class="field"><span>{{ t('Sprache') }}</span>
          <OptionMenu v-model="language" :label="t('Sprache')" :options="languages" />
        </div>
        <div class="field"><span>{{ t('Zeitzone') }}</span>
          <OptionMenu v-model:text="timezone" :label="t('Zeitzone')" :options="timezones" :maxlength="100" editable required />
        </div>
      </div>
      <div class="account-section-title preference-divider"><h2>{{ t('Fokus') }}</h2></div>
      <label v-if="savedMinutes !== undefined" class="field">{{ t('Kurze Pausen im Kalender überbrücken (Minuten)') }}
        <input v-model.number="mergeMinutes" type="number" min="0" max="1440" step="1" required :disabled="busy">
        <small class="muted">{{ t('Zeigt aufeinanderfolgende Timer derselben Aufgabe oder Aktivität als einen Block. Pausen zählen nie zur Arbeitszeit. 0 zeigt alle Abschnitte einzeln.') }}</small>
      </label>
      <label v-if="savedMinimum !== undefined" class="field">{{ t('Mindestdauer für Timer in Minuten') }}
        <input v-model.number="minimum" type="number" min="0" max="1440" step="1" required :disabled="busy">
        <small class="muted">{{ t('Kürzere Timer werden beim Stoppen samt Buchungsnotiz verworfen. Manuelle Buchungen bleiben erhalten. 0 deaktiviert den Filter.') }}</small>
      </label>
      <FocusModuleSettings v-model="focusModules" :busy="busy" />
      <label class="inline-field"><input v-model="tree" type="checkbox"> {{ t('Baum für das Wochenpensum im Fokus anzeigen') }}</label>
      <div class="account-section-title preference-divider"><h2>{{ t('Ideen') }}</h2></div>
      <RouterLink class="button secondary action-button" :to="{ name: 'account', query: { tab: 'files' } }"><Paperclip :size="16" />{{ t('Anhänge verwalten') }}</RouterLink>
      <div class="field share-preference">
        <span>{{ t('Standard-Collection fürs Teilen') }}</span>
        <OptionMenu v-model="shareCollection" :label="t('Standard-Collection fürs Teilen')" :options="shareOptions"
                    :icon="FolderInput" :disabled="busy || !shareCollections" />
        <p class="muted hint">{{ t('Geteilte Links und Texte werden direkt in der ausgewählten Collection gespeichert.') }}</p>
        <details><summary>{{ t('Vom Smartphone teilen') }}</summary><p class="muted hint">{{ t('Fehlt Mission im Android-Teilen-Menü? Öffne Mission über HTTPS in Chrome und wähle „App installieren“. Eine Verknüpfung allein reicht nicht. Danach kannst du auch aus Vivaldi teilen.') }}</p></details>
        <div v-if="shareCollectionsError" class="actions">
          <p class="muted hint" role="status">{{ t('Collections konnten nicht geladen werden.') }}</p>
          <button type="button" class="secondary compact" @click="refreshShareCollections(account.captureKey)">{{ t('Erneut versuchen') }}</button>
        </div>
      </div>
      <label class="inline-field"><input v-model="confirmIdeaDelete" name="confirm-idea-deletion" type="checkbox" :disabled="busy"> {{ t('Vor dem Löschen von Ideen nachfragen') }}</label>
      <div class="actions"><button class="primary" :disabled="busy || !settingsChanged">{{ t('Einstellungen speichern') }}</button></div>
    </form>

    <p v-if="error" class="notice" role="alert">{{ t(error) }}</p>
    <p v-if="message" class="account-verified" role="status"><CircleCheck :size="17" /> {{ t(message) }}</p>
    <FileManager v-if="tab === 'files'" />
    <AccountData v-if="tab === 'data'" />
    <AISettings v-if="tab === 'ai'" />
    <AdminAccounts v-if="tab === 'admin' && account.admin" />
  </div>
</template>
