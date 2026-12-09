<script setup lang="ts">
import { t } from '../../shared/i18n/language'
import { computed, ref } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import { account, api, type Account } from '../../app/session'
import PasswordField from './PasswordField.vue'

const route = useRoute()
const type = computed(() => String(route.name))
const email = ref('')
const password = ref('')
const repeat = ref('')
const busy = ref(false)
const error = ref('')
const done = ref(false)
const title = computed(() => type.value === 'email-verify' ? 'E-Mail bestätigen' : type.value === 'password-reset' ? 'Neues Passwort' : 'Passwort vergessen')

async function submit() {
  if (busy.value) return
  busy.value = true
  error.value = ''
  try {
    if (type.value === 'password-request') await api('/password/request', { email: email.value })
    if (type.value === 'password-reset') {
      if (password.value !== repeat.value) throw new Error('Die Passwörter stimmen nicht überein.')
      await api('/password/reset', { token: route.params.token, password: password.value })
      if (account.value) {
        account.value = await api<Account>('/session').catch(() => null)
      }
    }
    if (type.value === 'email-verify') {
      await api('/email/verify', { token: route.params.token })
      if (account.value) account.value = await api<Account>('/session').catch(() => account.value)
    }
    done.value = true
    password.value = repeat.value = ''
  } catch (cause) { error.value = (cause as Error).message }
  finally { busy.value = false }
}
</script>

<template>
  <section class="panel sign-in" aria-labelledby="account-link-title">
    <h1 id="account-link-title">{{ t(title) }}</h1>
    <div v-if="done" role="status">
      <p v-if="type === 'password-request'">{{ t('Wenn die Adresse mit einem aktiven Konto verbunden ist, erhältst du einen Link. Prüfe auch deinen Spam-Ordner.') }}</p>
      <p v-else-if="type === 'password-reset'">{{ t('Dein Passwort wurde geändert. Du kannst dich jetzt anmelden.') }}</p>
      <p v-else>{{ t('Die E-Mail-Adresse ist bestätigt.') }}</p>
    </div>
    <form v-else class="form" @submit.prevent="submit">
      <label v-if="type === 'password-request'" class="field">{{ t('E-Mail-Adresse') }}<input v-model="email" type="email" required maxlength="254" autocomplete="email"></label>
      <template v-if="type === 'password-reset'">
        <PasswordField v-model="password" :label="t('Neues Passwort')" required maxlength="1024" autocomplete="new-password" />
        <PasswordField v-model="repeat" :label="t('Passwort wiederholen')" required maxlength="1024" autocomplete="new-password" />
      </template>
      <p v-if="error" class="notice" role="alert">{{ t(error) }}</p>
      <button class="primary" :disabled="busy">{{ type === 'password-request' ? t('Link anfordern') : type === 'password-reset' ? t('Passwort setzen') : t('Adresse bestätigen') }}</button>
    </form>
    <RouterLink class="back-link" :to="{ name: account ? 'account' : 'login' }">{{ account ? t('Zum Konto') : t('Zur Anmeldung') }}</RouterLink>
  </section>
</template>
