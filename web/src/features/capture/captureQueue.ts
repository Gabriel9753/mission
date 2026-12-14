import { ref, shallowRef, watch } from 'vue'
import { account, api, ApiError, sessionVersion, setSession } from '../../app/session'
import { pendingFor, queueCapture, removeCapture, type CaptureKind, type PendingCapture } from './captureStorage'

const ownerStorage = 'mission-capture-owner'

function storedOwner() {
  try {
    const key = localStorage.getItem(ownerStorage)
    return key && /^[0-9a-f-]{36}$/.test(key) ? key : null
  } catch { return null }
}

export const captureOnline = ref(navigator.onLine)
export const captureOwner = ref(captureOnline.value ? null : storedOwner())
export const captureSessionKnown = ref(!captureOnline.value)
export const pendingCaptures = shallowRef<PendingCapture[]>([])
export const captureDelivery = shallowRef<Pick<PendingCapture, 'key' | 'owner' | 'kind' | 'collectionId'>>()
export const syncingCaptures = ref(false)
export const captureSyncError = ref('')

let retry: ReturnType<typeof setTimeout>
let channel: BroadcastChannel | undefined

export function useStoredCaptureOwner() {
  captureOwner.value ??= storedOwner()
  captureSessionKnown.value = true
}

export function startCaptureQueue() {
  try { channel = new BroadcastChannel('mission-capture') } catch { /* The queue is still shared through IndexedDB. */ }
  watch(sessionVersion, () => {
    captureOwner.value = account.value?.captureKey ?? null
    captureSessionKnown.value = true
    try {
      if (captureOwner.value) localStorage.setItem(ownerStorage, captureOwner.value)
      else localStorage.removeItem(ownerStorage)
    } catch { /* Online capture remains available. */ }
  })
  watch(captureOwner, () => {
    pendingCaptures.value = []
    captureDelivery.value = undefined
    captureSyncError.value = ''
    wakeQueue()
  }, { immediate: true })
  channel?.addEventListener('message', event => {
    const delivery = event.data
    if (delivery?.owner && delivery.owner === captureOwner.value) captureDelivery.value = delivery
    void refreshQueue()
  })
  window.addEventListener('storage', event => {
    if (event.key === ownerStorage || event.key === null) captureOwner.value = storedOwner()
  })
  window.addEventListener('online', () => { captureOnline.value = true; wakeQueue() })
  window.addEventListener('offline', () => { captureOnline.value = false })
  document.addEventListener('visibilitychange', () => { if (!document.hidden) wakeQueue() })
}

async function refreshQueue() {
  const key = captureOwner.value
  if (!key) return
  try {
    const entries = await pendingFor(key)
    if (key === captureOwner.value) pendingCaptures.value = entries.sort((a, b) => a.addedAt - b.addedAt)
  } catch { /* The composer can send directly when device storage is unavailable. */ }
}

function wakeQueue() {
  void refreshQueue().then(syncCaptures)
}

export function requestKey() {
  if (crypto.randomUUID) return crypto.randomUUID()
  const bytes = crypto.getRandomValues(new Uint8Array(16))
  bytes[6] = (bytes[6]! & 15) | 64
  bytes[8] = (bytes[8]! & 63) | 128
  const hex = Array.from(bytes, byte => byte.toString(16).padStart(2, '0')).join('')
  return [hex.slice(0, 8), hex.slice(8, 12), hex.slice(12, 16), hex.slice(16, 20), hex.slice(20)].join('-')
}

export function newCapture(owner: string, kind: CaptureKind, body: string, source: string, collectionId?: number): PendingCapture {
  return { key: requestKey(), owner, kind, body, source, collectionId, addedAt: Date.now() }
}

async function deliver(entry: PendingCapture) {
  const { key, owner, kind, title, body, source, collectionId } = entry
  let destination = collectionId
  try {
    await api('/capture', { key, owner, kind, title, body, source, collectionId })
  } catch (error) {
    if (error instanceof ApiError && error.status === 401 && captureOwner.value === owner) setSession(null)
    // A collection may have been deleted while a capture was waiting to sync.
    if (!(error instanceof ApiError && error.status === 404 && collectionId)) throw error
    await api('/capture', { key, owner, kind, title, body, source })
    destination = undefined
  }
  const delivery = { key, owner, kind, collectionId: destination }
  if (captureOwner.value === owner) captureDelivery.value = delivery
  channel?.postMessage(delivery)
}

export async function saveCapture(entry: PendingCapture) {
  if (entry.owner !== captureOwner.value) throw new Error('Melde dich mit dem Konto an, in dem du den Gedanken erfasst hast.')
  try {
    await queueCapture(entry)
  } catch {
    if (!captureOnline.value) throw new Error('Der Browser konnte den Eintrag nicht auf diesem Gerät vormerken.')
    await deliver(entry)
    return
  }
  await refreshQueue()
  channel?.postMessage('changed')
  void syncCaptures()
}

export async function syncCaptures() {
  clearTimeout(retry)
  const owner = captureOwner.value
  if (!owner || !captureOnline.value || syncingCaptures.value || !pendingCaptures.value.length) return
  syncingCaptures.value = true
  captureSyncError.value = ''
  let needsRetry = false
  // A server receipt makes simultaneous sends from tabs and retries after timeouts safe.
  for (const entry of pendingCaptures.value) {
    if (captureOwner.value !== owner || !captureOnline.value) break
    if (entry.owner !== owner) continue
    try {
      await deliver(entry)
      await removeCapture(entry.key)
      channel?.postMessage('changed')
    } catch (error) {
      if (captureOwner.value !== owner) break
      if (error instanceof ApiError && error.status === 403) {
        captureSyncError.value = error.message
        break
      }
      needsRetry = !(error instanceof ApiError) || error.status >= 500 || error.status === 429
      if (!needsRetry) captureSyncError.value = (error as Error).message
      break
    }
  }
  await refreshQueue()
  syncingCaptures.value = false
  if (pendingCaptures.value.length && !captureSyncError.value && !document.hidden && captureOnline.value) {
    retry = setTimeout(syncCaptures, needsRetry ? 15_000 : 0)
  }
}
