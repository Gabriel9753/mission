import { api } from '../../app/session'
import { t } from '../../shared/i18n/language'

export interface SourceState {
  processed: boolean
  processingError: string
  summary: string
  summaryError: string
  summaryPending: boolean
}

export interface IdeaLink extends SourceState {
  id?: number
  url: string
  title: string
  description: string
  video: boolean
  videoReady: boolean
  thumbnail: boolean
  thumbnailPending: boolean
}
export interface IdeaFile extends SourceState { excerpt?: string; id: number; name: string; mime: string; size: number; inlineKey?: string }
export interface IdeaNote { id: number; body: string; createdAt: string }
export interface IdeaCollection {
  id: number
  title: string
  description: string
  pinned: boolean
  archived: boolean
  activeIdeas: number
  archivedIdeas: number
  createdAt: string
  updatedAt: string
  owner: boolean
  canAdd: boolean
  canEdit: boolean
  shared: boolean
  ownerName: string
}
export interface Idea {
  title: string
  id: number
  body: string
  pinned: boolean
  completed: boolean
  taskId: number | null
  collectionId: number | null
  canEdit: boolean
  canManage: boolean
  canMove: boolean
  canSummarize: boolean
  expiresAt: string
  createdAt: string
  updatedAt?: string
  files?: IdeaFile[]
  link?: IdeaLink
  links?: IdeaLink[]
  notes?: IdeaNote[]
  summary?: string
  summaryError?: string
  summaryPending?: boolean
}

export const fileTypes = 'image/png,image/jpeg,image/gif,image/webp,application/pdf'
export const ideaBodyLimit = 128 * 1024
export const ideaBodyLimitMessage = 'Der Text darf höchstens 128 KiB enthalten.'

export function fileURL(id: number, download = false) {
  return '/api/v1/ideas/files/' + id + (download ? '?download=1' : '')
}

export function fileSize(size: number) {
  return size < 1048576 ? Math.max(1, Math.round(size / 1024)) + ' KB' : (size / 1048576).toFixed(1) + ' MB'
}

export function ideaLinks(idea: Idea): IdeaLink[] {
  return idea.links ?? (idea.link ? [idea.link] : [])
}

export function working(idea: Idea) {
  return !!(idea.summaryPending || ideaLinks(idea).some(link => !link.processed || link.summaryPending || link.thumbnailPending) ||
    idea.files?.some(file => file.mime === 'application/pdf' && (!file.processed || file.summaryPending)))
}

function encodeFile(file: File) {
  return new Promise<{name: string; data: string}>((resolve, reject) => {
    const reader = new FileReader()
    reader.onerror = () => reject(new Error('Eine Datei konnte nicht gelesen werden.'))
    reader.onload = () => resolve({ name: file.name, data: String(reader.result).split(',', 2)[1] ?? '' })
    reader.readAsDataURL(file)
  })
}

export async function saveIdea(id: number, body: string, files: File[], remove: number[], key: string, inlineKeys?: WeakMap<File, string>, collectionId?: number, title = '') {
  const uploads = await Promise.all(files.map(async file => ({ ...await encodeFile(file), inlineKey: inlineKeys?.get(file) })))
  return api<Idea>('/ideas', { id, title, body, files: uploads, remove, key, collectionId }, undefined, 46_000)
}

export type SearchKind = 'idea' | 'task' | 'goal' | 'review'
export type SearchHit = { ref: string; kind: SearchKind; title: string; details: string; status: string; at: string; day: string | null; semantic: boolean; canEdit: boolean; collectionId: number | null }
export type SearchResult = { hits: SearchHit[]; hybrid: boolean }
export function searchLibrary(query: string, scope: 'all' | 'ideas' | 'archive', kind: SearchKind | '', offset: number, signal: AbortSignal, textOnly = false, collection?: string) {
  const params = new URLSearchParams({q: query, scope, kind, offset: String(offset)})
  if (textOnly) params.set('textOnly', '1')
  if (collection) params.set('collection', collection)
  return api<SearchResult>('/search?' + params, undefined, signal)
}

export function kindLabel(kind: SearchKind) {
  return t(({ idea: 'Ideen', task: 'Aufgaben', goal: 'Ziele', review: 'Reflexionen' })[kind])
}

export function foundRoute(hit: SearchHit) {
  switch (hit.kind) {
    case 'idea': return { name: 'ideas', query: { idee: hit.ref, collection: hit.collectionId ?? undefined, archiv: hit.status === 'archived' ? '1' : undefined } }
    case 'goal': return { name: 'goals', query: { ziel: hit.ref } }
    case 'review': return { name: 'review', query: { tag: hit.ref } }
    case 'task': return hit.status === 'archived' ? { name: 'history', query: { typ: 'task', q: hit.title.slice(0, 120) } }
      : hit.day ? { name: 'plan', query: { tag: hit.day, ansicht: 'tag', aufgabe: hit.ref } } : { name: 'inbox', query: { aufgabe: hit.ref } }
  }
}
