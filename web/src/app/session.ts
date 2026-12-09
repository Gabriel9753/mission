import { onScopeDispose, ref } from 'vue'
import type { FocusModulePreference } from '../shared/focusModules'

export interface Account {
  captureKey: string
  username: string
  admin: boolean
  timezone: string
  theme: 'dark' | 'light' | 'sepia' | 'system'
  language: 'de' | 'en'
  palette: 'mint' | 'amber' | 'lavender' | 'ocean' | 'rose' | 'pine' | 'indigo' | 'copper'
  font: 'inter' | 'mono' | 'serif' | 'atkinson'
  focusTree: boolean
  focusStation: string
  focusVolume: number
  focusModules: FocusModulePreference[]
  skipIdeaDeleteConfirm: boolean
  shareCollectionId: number | null
  displayName: string
  email: string | null
  pendingEmail: string | null
  avatarVersion: number
  weeklyReminder: boolean
}

export const account = ref<Account | null>(null)
export const focusRevision = ref(0)
export const sessionVersion = ref(0)

export function setSession(value: Account | null) {
  sessionVersion.value++
  account.value = value
}

export class ApiError extends Error {
  constructor(readonly status: number, message: string) {
    super(message)
  }
}

export async function api<T>(path: string, body?: object, scope?: AbortSignal, timeoutMs = body === undefined ? 8000 : 15000): Promise<T> {
  const version = sessionVersion.value
  const timeout = AbortSignal.timeout(timeoutMs)
  const signal = scope ? AbortSignal.any([scope, timeout]) : timeout
  try {
    const response = await fetch('/api/v1' + path, body === undefined ? { signal } : {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body),
      signal,
    })
    if (!response.ok) {
      const payload = await response.json().catch(() => null)
      signal.throwIfAborted()
      const signingIn = path === '/session' && body !== undefined
      if (response.status === 401 && !signingIn && account.value && version === sessionVersion.value) setSession(null)
      throw new ApiError(response.status, payload?.error ?? 'Die Anfrage konnte nicht verarbeitet werden.')
    }
    if (body !== undefined && /^\/(tasks|series|goals|team|log|focus|ideas\/convert|data)(\/|$)/.test(path)) focusRevision.value++
    return response.status === 204 ? undefined as T : await response.json()
  } catch (error) {
    scope?.throwIfAborted()
    if (timeout.aborted) {
      throw new Error(body === undefined
        ? 'Die Ansicht konnte nicht rechtzeitig geladen werden. Bitte versuche es erneut.'
        : 'Der Server hat die Änderung noch nicht bestätigt. Prüfe den aktuellen Stand, bevor du es erneut versuchst.')
    }
    if (error instanceof ApiError) throw error
    throw new Error('Mission ist gerade nicht erreichbar.')
  }
}

export function usePageRead() {
  const controller = new AbortController()
  onScopeDispose(() => controller.abort())
  return <T>(path: string) => api<T>(path, undefined, controller.signal)
}
