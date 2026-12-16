<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch, watchEffect } from 'vue'
import { RouterLink, RouterView, useRoute, useRouter } from 'vue-router'
import { ArrowUpRight, CloudOff, Database, Ellipsis, ExternalLink, LogOut, Users, X } from '@lucide/vue'
import { account, api, ApiError, setSession, type Account } from './session'
import { tabTimer } from '../shared/planner'
import CommandPalette from './CommandPalette.vue'
import AccountAvatar from '../features/account/AccountAvatar.vue'
import FocusEntry from '../features/focus/FocusEntry.vue'
import NavigationLink from './NavigationLink.vue'
import CaptureLauncher from './CaptureLauncher.vue'
import { accountShortcut, afterLogin, captureRoute, databaseShortcut, databaseURL, managementRoute, managementShortcut, mobileDestinations, mobileMore, workspaceGroups } from './navigation'
import { captureDelivery, captureOwner, useStoredCaptureOwner } from '../features/capture/captureQueue'
import { locale, setLanguage, t } from '../shared/i18n/language'

const router = useRouter()
const route = useRoute()
const loaded = ref(false)
const problem = ref('')
const loading = ref(false)
const signingOut = ref(false)
const mobileMenu = ref<HTMLDialogElement>()
const colorScheme = window.matchMedia('(prefers-color-scheme: light)')
const lightSystem = ref(colorScheme.matches)
const updateScheme = (event: MediaQueryListEvent) => { lightSystem.value = event.matches }
const publicPages = ['login', 'invite', 'password-request', 'password-reset', 'email-verify']
const quickCapture = computed(() => route.name === 'capture')
const workspace = computed(() => Boolean(account.value) && !publicPages.includes(String(route.name)) && route.name !== 'focus' && !quickCapture.value)
const managingAccounts = computed(() => route.name === 'account' && route.query.tab === 'admin' && account.value?.admin)
const main = ref<HTMLElement>()
const titles: Record<string, string> = {
  ...Object.fromEntries(workspaceGroups.flat().map(item => [item.name, item.label])),
  focus: 'Fokus', review: 'Wochenrückblick', account: 'Dein Konto', login: 'Anmelden', invite: 'Konto erstellen', search: 'Suche',
  'password-request': 'Passwort vergessen', 'password-reset': 'Neues Passwort', 'email-verify': 'E-Mail bestätigen', capture: 'Gedanke festhalten',
}
watchEffect(() => {
  const title = titles[String(route.name)]
  document.title = (tabTimer.value && account.value ? tabTimer.value + ' · ' : '') + (title ? t(title) + ' · Mission' : 'Mission')
})

async function redirect() {
  if (!quickCapture.value && !publicPages.includes(String(route.name)) && !account.value) {
    await router.replace({ name: 'login', query: route.fullPath === '/' ? {} : { weiter: route.fullPath } })
  } else if (route.name === 'login' && account.value) {
    await router.replace(afterLogin(router, route.query.weiter))
  }
}

async function load() {
  if (loading.value) return
  loading.value = true
  problem.value = ''
  try {
    if (!navigator.onLine) {
      useStoredCaptureOwner()
      problem.value = 'Mission ist gerade nicht erreichbar.'
      return
    }
    try {
      setSession(await api<Account>('/session', undefined, quickCapture.value ? AbortSignal.timeout(2500) : undefined))
    } catch (error) {
      if (!(error instanceof ApiError && error.status === 401)) {
        useStoredCaptureOwner()
        problem.value = (error as Error).message
        return
      }
      setSession(null)
    }
    await redirect()
    loaded.value = true
  } finally {
    loading.value = false
  }
}

function retryConnection() {
  if (!loaded.value && navigator.onLine && !document.hidden) void load()
}
watch(captureDelivery, value => { if (value) retryConnection() })

async function signOut() {
  signingOut.value = true
  problem.value = ''
  try {
    await api('/logout', {})
    setSession(null)
    await router.replace({ name: 'login' })
  } catch (error) {
    problem.value = (error as Error).message
  } finally {
    signingOut.value = false
  }
}

watch(() => route.name, () => {
  mobileMenu.value?.close()
  if (loaded.value) void redirect()
})
watch(() => Boolean(account.value), signedIn => {
  if (!signedIn && loaded.value && !signingOut.value) void redirect()
})
watchEffect(() => {
  const mode = account.value?.theme ?? 'dark'
  const root = document.documentElement
  root.dataset.theme = mode === 'system' ? (lightSystem.value ? 'light' : 'dark') : mode
  root.dataset.palette = account.value?.palette ?? 'mint'
  root.dataset.font = account.value?.font ?? 'inter'
  if (account.value?.language) setLanguage(account.value.language)
  root.lang = locale().slice(0, 2)
  document.querySelector('meta[name="theme-color"]')?.setAttribute('content', getComputedStyle(root).getPropertyValue('--background').trim())
})
onMounted(async () => {
  colorScheme.addEventListener('change', updateScheme)
  window.addEventListener('online', retryConnection)
  document.addEventListener('visibilitychange', retryConnection)
  await router.isReady()
  await load()
})
onUnmounted(() => {
  colorScheme.removeEventListener('change', updateScheme)
  window.removeEventListener('online', retryConnection)
  document.removeEventListener('visibilitychange', retryConnection)
})
</script>

<template>
  <div :class="['app-frame', { 'workspace-frame': workspace, 'focus-frame': route.name === 'focus' }]">
    <button v-if="workspace" class="skip-content" type="button" @click="main?.focus()">{{ t('Zum Inhalt springen') }}</button>
    <aside v-if="workspace" class="workspace-sidebar">
      <RouterLink class="brand" :to="{ name: 'home' }">
        <span class="brand-mark" aria-hidden="true"><ArrowUpRight :size="21" :stroke-width="2.6" /></span>Mission
      </RouterLink>
      <nav class="workspace-nav" :aria-label="t('Arbeitsbereich')">
        <div v-for="group in workspaceGroups" :key="group[0].name" class="workspace-nav-group">
          <NavigationLink v-for="item in group" :key="item.name" :item="item" />
        </div>
      </nav>
      <nav class="mobile-nav" :aria-label="t('Arbeitsbereich')">
        <NavigationLink v-for="item in mobileDestinations" :key="item.name" :item="item" short />
        <button type="button" aria-haspopup="dialog" :class="{ 'mobile-nav-current': managingAccounts || mobileMore.some(item => item.name === route.name) }" @click="mobileMenu?.showModal()">
          <Ellipsis :size="20" aria-hidden="true" /><span>{{ t('Mehr') }}</span>
        </button>
      </nav>
      <dialog ref="mobileMenu" class="panel mobile-navigation-sheet" aria-labelledby="mobile-navigation-title"
              @click.self="mobileMenu?.close()">
        <div>
          <header><h2 id="mobile-navigation-title">{{ t('Arbeitsbereich') }}</h2><button type="button" class="icon-button" :aria-label="t('Schließen')" @click="mobileMenu?.close()"><X :size="20" /></button></header>
          <nav class="mobile-more-links">
            <NavigationLink v-for="item in mobileMore" :key="item.name" :item="item" @click="mobileMenu?.close()" />
            <RouterLink v-if="account?.admin" :to="managementRoute" exact-active-class="account-route-match"
                        :class="{ 'router-link-exact-active': managingAccounts }" :aria-current-value="managingAccounts ? 'page' : 'false'" @click="mobileMenu?.close()">
              <Users :size="18" aria-hidden="true" />{{ t('Konten verwalten') }}
            </RouterLink>
            <a v-if="account?.admin" :href="databaseURL" target="_blank" rel="noopener" @click="mobileMenu?.close()"><Database :size="18" />{{ t('Datenbank') }}<ExternalLink class="more-external" :size="14" /></a>
          </nav>
        </div>
      </dialog>
      <nav v-if="account?.admin" class="workspace-nav workspace-admin-nav" :aria-label="t('Verwaltung')">
        <RouterLink class="shortcut-link" :to="managementRoute" exact-active-class="account-route-match"
                    :class="{ 'router-link-exact-active': managingAccounts }" :aria-current-value="managingAccounts ? 'page' : 'false'"
                    :aria-label="t('Konten verwalten')" :aria-description="t('Tastaturkürzel') + ' ' + managementShortcut">
          <Users :size="18" aria-hidden="true" /><span class="workspace-nav-label">{{ t('Konten verwalten') }}</span>
          <span class="nav-hint" aria-hidden="true"><span class="hint-destination">{{ t('Konten verwalten') }}</span><kbd>{{ managementShortcut }}</kbd></span>
        </RouterLink>
        <a class="shortcut-link" :href="databaseURL" target="_blank" rel="noopener"
           :aria-label="t('Datenbank')" :aria-description="t('Tastaturkürzel') + ' ' + databaseShortcut">
          <Database :size="18" aria-hidden="true" /><span class="workspace-nav-label">{{ t('Datenbank') }}</span>
          <span class="nav-hint" aria-hidden="true"><span class="hint-destination">{{ t('Datenbank') }}</span><kbd>{{ databaseShortcut }}</kbd></span>
        </a>
      </nav>
      <div class="sidebar-account">
        <RouterLink class="account-name shortcut-link" :to="{ name: 'account' }" :aria-label="t('Konto')"
                    :aria-description="t('Tastaturkürzel') + ' ' + accountShortcut">
          <AccountAvatar v-if="account" :username="account.username" :name="account.displayName" :version="account.avatarVersion" />
          <span class="account-label">{{ account?.displayName || account?.username }}</span>
          <span class="nav-hint" aria-hidden="true"><span class="hint-destination">{{ t('Konto') }}</span><kbd>{{ accountShortcut }}</kbd></span>
        </RouterLink>
        <button class="icon-button" :disabled="signingOut" :aria-label="t('Abmelden')" :title="t('Abmelden')" @click="signOut"><LogOut :size="17" /></button>
      </div>
    </aside>
    <header v-if="route.name !== 'focus' && !quickCapture" :class="['topbar', { 'workspace-topbar': workspace }]">
      <RouterLink v-if="!workspace" class="brand" :to="{ name: 'home' }">
        <span class="brand-mark" aria-hidden="true"><ArrowUpRight :size="21" :stroke-width="2.6" /></span>Mission
      </RouterLink>
      <RouterLink v-else class="brand mobile-brand" :to="{ name: 'home' }">
        <span class="brand-mark" aria-hidden="true"><ArrowUpRight :size="18" :stroke-width="2.6" /></span>Mission
      </RouterLink>
      <FocusEntry v-if="workspace" />
      <div v-if="workspace" class="account-menu">
        <CommandPalette />
        <RouterLink class="icon-button mobile-account shortcut-link" :to="{ name: 'account' }" :aria-label="t('Konto')"
                    :aria-description="t('Tastaturkürzel') + ' ' + accountShortcut">
          <AccountAvatar v-if="account" :username="account.username" :name="account.displayName" :version="account.avatarVersion" /><span class="nav-hint" aria-hidden="true"><kbd>{{ accountShortcut }}</kbd></span>
        </RouterLink>
      </div>
    </header>
    <FocusEntry v-if="quickCapture && account" v-show="false" />
    <CommandPalette v-if="route.name === 'focus' && account" hidden-trigger />
    <main ref="main" tabindex="-1" :class="['content', {
      'auth-content': publicPages.includes(String(route.name)), 'workspace-content': workspace, 'workspace-calendar': workspace && route.name === 'log',
      'focus-content': route.name === 'focus', 'capture-content': quickCapture,
    }]">
      <section v-if="problem && !loaded && captureOwner && !quickCapture" class="panel connection-panel">
        <CloudOff :size="21" aria-hidden="true" />
        <h1>{{ t('Mission ist gerade nicht erreichbar.') }}</h1>
        <div class="actions"><RouterLink class="button primary" :to="captureRoute(route.fullPath)">{{ t('Gedanke festhalten') }}</RouterLink>
          <button type="button" class="secondary" @click="load">{{ t('Erneut versuchen') }}</button></div>
      </section>
      <div v-else-if="problem && !quickCapture" class="notice" role="alert">
        {{ t(problem) }}
        <button v-if="!loaded" class="secondary" @click="load">{{ t('Erneut versuchen') }}</button>
      </div>
      <RouterView v-if="quickCapture || loaded && (account || publicPages.includes(String(route.name)))" :key="String(route.name)" />
      <p v-else-if="!problem" class="app-loading" role="status">{{ t('Lädt …') }}</p>
    </main>
    <div v-if="workspace && route.name === 'account'" class="mobile-sign-out">
      <button class="secondary" :disabled="signingOut" @click="signOut">{{ t('Abmelden') }}</button>
    </div>
    <CaptureLauncher v-if="workspace" />
  </div>
</template>
