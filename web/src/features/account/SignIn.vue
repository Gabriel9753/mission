<script setup lang="ts">
import { t } from '../../shared/i18n/language'
import { computed, onMounted, ref, watch } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { api, setSession, type Account } from '../../app/session'
import { afterLogin } from '../../app/navigation'
import PasswordField from './PasswordField.vue'

const route = useRoute()
const router = useRouter()
const invite = computed(() => route.name === 'invite')
const username = ref('')
const password = ref('')
const busy = ref(false)
const error = ref('')
const oidcEnabled = ref(false)
const oidcError = computed(() => route.query.oidc === 'unlinked'
  ? 'Dieses Authentik-Konto ist keinem aktiven Mission-Konto zugeordnet.'
  : route.query.oidc === 'failed' ? 'Die Anmeldung mit Authentik ist fehlgeschlagen.' : '')

onMounted(async () => {
  oidcEnabled.value = await api<{ enabled: boolean }>('/auth/oidc').then(result => result.enabled).catch(() => false)
})

watch(() => route.fullPath, () => {
  username.value = ''
  password.value = ''
  error.value = ''
})

async function submit() {
  if (busy.value) return
  busy.value = true
  error.value = ''
  const body = { username: username.value, password: password.value }
  try {
    setSession(invite.value
      ? await api<Account>('/invitations/accept', { ...body, token: route.params.token })
      : await api<Account>('/session', body))
    await router.replace(invite.value ? { name: 'home' } : afterLogin(router, route.query.weiter))
  } catch (cause) {
    error.value = (cause as Error).message
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <section class="panel sign-in" aria-labelledby="sign-in-title">
    <h1 id="sign-in-title">{{ invite ? t('Konto erstellen') : t('Anmelden') }}</h1>
    <p v-if="invite" class="muted">{{ t('Wähle einen Benutzernamen und ein Passwort für dein Mission-Konto.') }}</p>
    <form class="form" @submit.prevent="submit">
      <div class="field">
        <label for="username">{{ t('Benutzername') }}</label>
        <input id="username" v-model="username" autocomplete="username" autocapitalize="none" autofocus
               spellcheck="false" maxlength="32" required>
      </div>
      <PasswordField v-model="password" :label="t('Passwort')" required maxlength="1024"
                     :autocomplete="invite ? 'new-password' : 'current-password'" />
      <p v-if="error" class="notice" role="alert">{{ t(error) }}</p>
      <button class="primary" :disabled="busy">
        {{ busy ? t('Bitte warten …') : invite ? t('Konto erstellen') : t('Anmelden') }}
      </button>
    </form>
    <p v-if="!invite && oidcError" class="notice" role="alert">{{ t(oidcError) }}</p>
    <div v-if="!invite && oidcEnabled" class="back-link">
      <a class="button secondary" href="/auth/oidc/start">{{ t('Mit Authentik anmelden') }}</a>
    </div>
    <RouterLink v-if="invite" class="back-link" :to="{ name: 'login' }">{{ t('Zur Anmeldung') }}</RouterLink>
    <RouterLink v-else class="back-link" :to="{ name: 'password-request' }">{{ t('Passwort vergessen?') }}</RouterLink>
  </section>
</template>
