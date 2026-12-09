<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { ChevronDown, Copy, KeyRound, ListFilter, RotateCw, Search, ShieldCheck, UserPlus } from '@lucide/vue'
import { account, api } from '../../app/session'
import { locale, t } from '../../shared/i18n/language'
import { timestamp, useAction } from '../../shared/planner'
import ActionFeedback from '../../shared/ui/ActionFeedback.vue'
import EditorDialog from '../../shared/ui/EditorDialog.vue'
import OptionMenu from '../../shared/ui/OptionMenu.vue'
import AccountAvatar from './AccountAvatar.vue'
import PasswordField from './PasswordField.vue'

type Role = 'member' | 'admin'
type AccountStatus = 'active' | 'disabled'
type User = {
  id: number; username: string; displayName: string; email: string | null; pendingEmail: string | null
  admin: boolean; disabled: boolean; self: boolean; createdAt: string; lastLoginAt: string | null
  webSessions: number; clipperSessions: number; identityIssuers: string[]
}
type Draft = { username: string; displayName: string; role: Role; status: AccountStatus; password: string }
const users = ref<User[]>()
const query = ref('')
const statusFilter = ref<'' | AccountStatus>('')
const roleFilter = ref<'' | Role>('')
const editing = ref<User>()
const draft = ref<Draft>()
const revoking = ref(false)
const feedback = ref('')
const link = ref('')
const linkInput = ref<HTMLInputElement>()
const copied = ref(false)
const { busy, error, run } = useAction()
const invite = useAction()

const roleOptions = [{ value: 'member', label: 'Mitglied' }, { value: 'admin', label: 'Admin' }] as const
const statusOptions = [{ value: 'active', label: 'Aktiv' }, { value: 'disabled', label: 'Gesperrt' }] as const
const roleFilters = [{ value: '', label: 'Alle Rollen' }, ...roleOptions] as const
const statusFilters = [{ value: '', label: 'Alle Status' }, ...statusOptions] as const
const filtered = computed(() => {
  const term = query.value.trim().toLocaleLowerCase(locale())
  return (users.value ?? []).filter(user =>
    (!roleFilter.value || roleFilter.value === (user.admin ? 'admin' : 'member')) &&
    (!statusFilter.value || statusFilter.value === (user.disabled ? 'disabled' : 'active')) &&
    (!term || [user.username, user.displayName, user.email, user.pendingEmail].some(value => value?.toLocaleLowerCase(locale()).includes(term))))
})
const otherSessions = computed(() => {
  const user = editing.value
  return user ? Math.max(0, user.webSessions - Number(user.self)) + user.clipperSessions : 0
})

async function load() {
  users.value = await api<User[]>('/admin/accounts')
  const self = users.value.find(user => user.self)
  if (self && account.value && (account.value.username !== self.username || account.value.displayName !== self.displayName)) {
    account.value = { ...account.value, username: self.username, displayName: self.displayName }
  }
  if (editing.value) editing.value = users.value.find(user => user.id === editing.value?.id)
}
onMounted(() => { void run(load) })

function edit(user?: User) {
  error.value = ''
  editing.value = user
  draft.value = { username: user?.username ?? '', displayName: user?.displayName ?? '', role: user?.admin ? 'admin' : 'member',
    status: user?.disabled ? 'disabled' : 'active', password: '' }
  if (user) void run(load)
}

function close() {
  draft.value = undefined
  editing.value = undefined
  error.value = ''
}

function save() {
  const values = draft.value
  if (!values) return
  const user = editing.value
  void run(async () => {
    await api('/admin/accounts', { id: user?.id ?? 0, username: values.username, displayName: values.displayName,
      admin: values.role === 'admin', disabled: values.status === 'disabled', password: values.password })
    feedback.value = user ? 'Konto gespeichert.' : 'Konto angelegt.'
    close()
    if (!user) {
      query.value = ''
      roleFilter.value = ''
      statusFilter.value = ''
    }
    await load()
  })
}

function revoke() {
  const user = editing.value
  if (!user) return
  void run(async () => {
    await api('/admin/accounts/revoke-sessions', { id: user.id })
    revoking.value = false
    feedback.value = 'Sitzungen beendet.'
    await load()
  })
}

function invitation() {
  copied.value = false
  void invite.run(async () => { link.value = (await api<{ url: string }>('/invitations', {})).url })
}

async function copy() {
  try { await navigator.clipboard.writeText(link.value); copied.value = true }
  catch { linkInput.value?.focus(); linkInput.value?.select() }
}
</script>

<template>
  <section class="panel account-section admin-accounts" aria-labelledby="admin-accounts-title">
    <header class="admin-accounts-heading">
      <div class="account-section-title"><h2 id="admin-accounts-title">{{ t('Konten') }}</h2>
        <p v-if="users" role="status">{{ filtered.length }} / {{ users.length }} {{ t('Konten') }}</p>
      </div>
      <button type="button" class="primary action-button" :disabled="busy" @click="edit()"><UserPlus :size="16" />{{ t('Konto anlegen') }}</button>
    </header>
    <div class="admin-account-filters">
      <label class="history-search admin-account-search"><Search :size="16" aria-hidden="true" />
        <input v-model="query" type="search" :aria-label="t('Konten durchsuchen')" :placeholder="t('Konten suchen')">
      </label>
      <OptionMenu v-model="roleFilter" :label="t('Rolle')" :options="roleFilters" :icon="ListFilter" />
      <OptionMenu v-model="statusFilter" :label="t('Status')" :options="statusFilters" />
      <button type="button" class="icon-button" :aria-label="t('Konten neu laden')" :title="t('Konten neu laden')" :disabled="busy" @click="run(load)"><RotateCw :size="16" /></button>
    </div>
    <div v-if="error && !draft" class="notice" role="alert">{{ t(error) }}</div>
    <ActionFeedback :message="t(feedback)" />
    <div v-if="filtered.length" class="account-table-scroll" :aria-busy="busy">
      <table class="account-table admin-account-table" :aria-label="t('Kontenliste')">
        <thead><tr><th scope="col">{{ t('Konto') }}</th><th scope="col">{{ t('Rolle') }}</th><th scope="col">{{ t('Status') }}</th>
          <th scope="col" class="admin-last-login">{{ t('Letzte Anmeldung') }}</th><th scope="col" class="admin-sessions">{{ t('Sitzungen') }}</th>
          <th scope="col"><span class="sr-only">{{ t('Bearbeiten') }}</span></th></tr></thead>
        <tbody><tr v-for="user in filtered" :key="user.id">
          <td><div class="admin-account-identity">
            <AccountAvatar :username="user.username" :name="user.displayName" />
            <div class="admin-account-name"><strong>{{ user.displayName || user.username }}</strong>
              <small v-if="user.displayName || user.self" class="muted"><template v-if="user.displayName">@{{ user.username }}</template><template v-if="user.displayName && user.self"> · </template><template v-if="user.self">{{ t('Dein Konto') }}</template></small>
              <small v-if="user.email" class="muted">{{ user.email }}</small>
              <small class="admin-account-mobile-role">{{ user.admin ? t('Admin') : t('Mitglied') }}</small>
            </div>
          </div></td>
          <td><span class="admin-account-role"><ShieldCheck v-if="user.admin" :size="14" aria-hidden="true" />{{ user.admin ? t('Admin') : t('Mitglied') }}</span></td>
          <td><span class="account-status" :class="{ 'account-disabled': user.disabled }"><i aria-hidden="true"></i>{{ user.disabled ? t('Gesperrt') : t('Aktiv') }}</span></td>
          <td class="admin-last-login"><time v-if="user.lastLoginAt" :datetime="user.lastLoginAt">{{ timestamp(user.lastLoginAt) }}</time><span v-else class="muted">—</span></td>
          <td class="admin-sessions">{{ user.webSessions + user.clipperSessions }}</td>
          <td><button type="button" class="secondary compact" :aria-label="t('Konto bearbeiten: ') + user.username" :disabled="busy" @click="edit(user)">{{ t('Bearbeiten') }}</button></td>
        </tr></tbody>
      </table>
    </div>
    <p v-else-if="users" class="admin-accounts-empty muted">{{ t('Keine passenden Konten.') }}</p>
    <p v-else-if="busy" class="admin-accounts-empty muted" role="status">{{ t('Lädt …') }}</p>
  </section>

  <details class="panel admin-invites">
    <summary><UserPlus :size="16" aria-hidden="true" />{{ t('Einladungslink') }}<ChevronDown :size="15" aria-hidden="true" /></summary>
    <div class="admin-invite-body">
      <p class="muted hint">{{ t('Einladungen gelten sieben Tage und können einmal verwendet werden.') }}</p>
      <div v-if="link" class="link-row">
        <input ref="linkInput" :value="link" :aria-label="t('Einladungslink')" readonly>
        <button type="button" class="secondary action-button" @click="copy"><Copy :size="16" />{{ t('Kopieren') }}</button>
      </div>
      <p v-if="invite.error.value" class="notice" role="alert">{{ t(invite.error.value) }}</p>
      <p v-if="copied" class="muted hint" role="status">{{ t('Link kopiert.') }}</p>
      <button type="button" class="secondary action-button" :disabled="invite.busy.value" @click="invitation">{{ t('Link erstellen') }}</button>
    </div>
  </details>

  <EditorDialog v-if="draft" class="admin-account-dialog" :title="t(editing ? 'Konto bearbeiten' : 'Konto anlegen')"
                :submit-label="t(editing ? 'Speichern' : 'Konto anlegen')" :busy="busy" :error="revoking ? '' : error" @submit="save" @close="close">
    <div class="form-row">
      <label class="field">{{ t('Benutzername') }}<input v-model="draft.username" required maxlength="32" autocomplete="off" autocapitalize="none" autofocus></label>
      <label class="field">{{ t('Anzeigename') }}<input v-model="draft.displayName" maxlength="80" autocomplete="off"></label>
    </div>
    <div v-if="!editing?.self" class="admin-access-fields">
      <div class="form-row">
        <div class="field"><span>{{ t('Rolle') }}</span><OptionMenu v-model="draft.role" :label="t('Rolle')" :options="roleOptions" :disabled="busy" /></div>
        <div v-if="editing" class="field"><span>{{ t('Status') }}</span><OptionMenu v-model="draft.status" :label="t('Status')" :options="statusOptions" :disabled="busy" /></div>
      </div>
      <PasswordField v-model="draft.password" :label="t(editing ? 'Neues Passwort' : 'Passwort')" :required="!editing" maxlength="1024"
                     autocomplete="new-password" :placeholder="editing ? t('Optional') : undefined" />
      <p v-if="editing" class="muted hint">{{ t('Änderungen an Passwort, Rolle oder Sperrstatus beenden vorhandene Sitzungen.') }}</p>
    </div>
    <template v-if="editing">
      <dl class="admin-account-details">
        <div><dt>{{ t('Erstellt am') }}</dt><dd>{{ timestamp(editing.createdAt) }}</dd></div>
        <div><dt>{{ t('Letzte Anmeldung') }}</dt><dd>{{ editing.lastLoginAt ? timestamp(editing.lastLoginAt) : '—' }}</dd></div>
        <div v-if="editing.email"><dt>{{ t('Bestätigte E-Mail') }}</dt><dd>{{ editing.email }}</dd></div>
        <div v-if="editing.pendingEmail"><dt>{{ t('E-Mail wartet auf Bestätigung') }}</dt><dd>{{ editing.pendingEmail }}</dd></div>
        <div v-if="editing.identityIssuers.length"><dt>{{ t('Verknüpfte Anmeldedienste') }}</dt><dd><ul><li v-for="issuer in editing.identityIssuers" :key="issuer">{{ issuer }}</li></ul></dd></div>
        <div><dt>{{ t('Aktive Sitzungen') }}</dt><dd>{{ editing.webSessions }} {{ t('Web') }} · {{ editing.clipperSessions }} {{ t('Clipper') }}</dd></div>
      </dl>
      <button v-if="otherSessions" type="button" class="secondary action-button admin-revoke" :disabled="busy" @click="error = ''; revoking = true">
        <KeyRound :size="16" />{{ t(editing.self ? 'Andere Sitzungen beenden' : 'Sitzungen beenden') }}
      </button>
    </template>
  </EditorDialog>

  <EditorDialog v-if="editing && revoking" class="settings-confirm" :title="t('Sitzungen beenden?')" :submit-label="t('Sitzungen beenden')"
                :busy="busy" :error="error" @submit="revoke" @close="revoking = false; error = ''">
    <p>{{ t(editing.self ? 'Alle anderen Browser- und Clipper-Sitzungen deines Kontos werden abgemeldet.' : 'Alle Browser- und Clipper-Sitzungen dieses Kontos werden abgemeldet.') }}</p>
  </EditorDialog>
</template>
