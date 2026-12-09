import { watch } from 'vue'
import { account, api } from '../../app/session'
import type { IdeaCollection } from '../library/ideaLibrary'

type ShareCollection = Pick<IdeaCollection, 'id' | 'title' | 'archived'>
type CachedShareSettings = { owner: string; defaultId: number | null; collections?: ShareCollection[] }
const storageKey = 'mission-share-collections'

export function cachedShareSettings(owner: string): CachedShareSettings {
  try {
    const cached = JSON.parse(localStorage.getItem(storageKey) ?? 'null') as CachedShareSettings | null
    if (cached?.owner === owner) return cached
  } catch { /* The online settings are still available. */ }
  return { owner, defaultId: null }
}

function cache(settings: CachedShareSettings) {
  try { localStorage.setItem(storageKey, JSON.stringify(settings)) } catch { /* Offline caching is optional. */ }
}

watch(account, (current, previous) => {
  if (current) {
    cache({ ...cachedShareSettings(current.captureKey), defaultId: current.shareCollectionId })
  } else if (previous) {
    try { localStorage.removeItem(storageKey) } catch { /* Storage is unavailable. */ }
  }
})

export async function loadShareCollections(owner: string, signal?: AbortSignal) {
  const rows = await api<IdeaCollection[] | null>('/ideas/collections', undefined, signal)
  const collections = (rows ?? []).filter(collection => collection.canAdd).map(({ id, title, archived }) => ({ id, title, archived }))
  if (account.value?.captureKey === owner) {
    cache({ owner, defaultId: account.value.shareCollectionId, collections })
  }
  return collections
}
