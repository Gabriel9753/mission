import { ref, watch } from 'vue'
import { account, api } from '../../app/session'

type Suggestion = { title: string; count: number }
type IndexedTitle = Suggestion & { normalized: string; words: string[] }
const titles = ref<IndexedTitle[]>([])
let pending: Promise<void> | undefined
let loadedAt = 0

watch(() => account.value?.username, () => {
  pending = undefined
  loadedAt = 0
  titles.value = []
}, { flush: 'sync' })

function normalize(text: string) {
  return text.toLowerCase().replaceAll('ß', 'ss').normalize('NFD').replace(/\p{M}/gu, '').replace(/[^\p{L}\p{N}]+/gu, ' ').trim()
}

function indexed(item: Suggestion): IndexedTitle {
  const normalized = normalize(item.title)
  return { ...item, normalized, words: normalized.split(' ') }
}

export function warmTaskSuggestions() {
  if (pending || !account.value || Date.now() - loadedAt < 120_000) return
  const username = account.value.username
  const request = api<Suggestion[]>('/tasks/suggestions').then(rows => {
    if (pending !== request || account.value?.username !== username) return
    titles.value = (rows ?? []).map(indexed)
    loadedAt = Date.now()
  }).catch(() => {}).finally(() => { if (pending === request) pending = undefined })
  pending = request
}

export function recordTaskTitle(title: string) {
  title = title.trim()
  const previous = titles.value.find(item => item.title.toLowerCase() === title.toLowerCase())
  titles.value = [indexed({ title, count: (previous?.count ?? 0) + 1 }), ...titles.value.filter(item => item !== previous)].slice(0, 4000)
}

function nearPrefix(typed: string, candidate: string) {
  const size = typed.length
  if (size < 4 || candidate.length < size - 1) return false
  let index = 0
  while (index < size && typed[index] === candidate[index]) index++
  if (index === size) return true
  const remainder = typed.slice(index + 1)
  const rest = candidate.slice(index + 1)
  return rest.startsWith(remainder) || candidate.slice(index).startsWith(remainder) ||
    rest.startsWith(typed.slice(index)) ||
    (typed[index] === candidate[index + 1] && typed[index + 1] === candidate[index] && candidate.slice(index + 2).startsWith(typed.slice(index + 2)))
}

export function suggestTaskTitles(raw: string) {
  const query = normalize(raw)
  if (query.length < 2 || query.length > 240) return []
  const words = query.split(' ')
  const matches: { title: string; score: number; count: number }[] = []
  for (const item of titles.value) {
    if (item.title.trim().toLowerCase() === raw.trim().toLowerCase()) continue
    let score = 0
    if (item.normalized.startsWith(query)) score = 5
    else if (words.every(word => item.words.some(candidate => candidate.startsWith(word)))) score = 4
    else if (item.normalized.includes(query)) score = 3
    else if (words.every(word => item.words.some(candidate => candidate.startsWith(word) || nearPrefix(word, candidate)))) score = 2
    if (score) matches.push({ title: item.title, score, count: item.count })
  }
  return matches.sort((a, b) => b.score - a.score || b.count - a.count || a.title.localeCompare(b.title, 'de')).slice(0, 4)
}
