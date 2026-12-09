import { ref } from 'vue'
import { english } from './english'

type Language = 'de' | 'en'

function previousLanguage(): Language {
  try { return localStorage.getItem('mission-interface-language') === 'en' ? 'en' : 'de' }
  catch { return 'de' }
}

const current = ref<Language>(previousLanguage())

export function setLanguage(language: Language) {
  current.value = language
  try { localStorage.setItem('mission-interface-language', language) } catch { /* The account preference still applies. */ }
}

export function t(text: string | null | undefined): string {
  if (text == null) return ''
  return current.value === 'en' && Object.hasOwn(english, text) ? english[text]! : text
}

export function locale() { return current.value === 'en' ? 'en-GB' : 'de-DE' }
