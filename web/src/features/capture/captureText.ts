import { reactive, ref, watch } from 'vue'
import { captureOwner } from './captureQueue'

export function webLink(value: string): URL | null {
  if (!/^https?:\/\//i.test(value) || /[\s<>\\]/.test(value)) return null
  try {
    const url = new URL(value)
    return url.hostname && !url.username && !url.password ? url : null
  } catch { return null }
}

export function splitSource(value: string) {
  const body = value.trim()
  const boundary = body.lastIndexOf('\n\n')
  const tail = boundary < 0 ? body : body.slice(boundary + 2).trim()
  const link = webLink(tail)
  return link ? { text: boundary < 0 ? '' : body.slice(0, boundary).trim(), link } : { text: value, link: null }
}

export const quickDraft = reactive({ body: '', source: '' })
export const shareError = ref('')
export const sharedDraft = ref(false)

export function editQuickDraft() { sharedDraft.value = false }

export function prepareCaptureRoute() {
  const embedded = document.getElementById('mission-share')
  if (location.pathname === '/erfassen' || location.pathname === '/teilen') {
    history.replaceState(history.state, '', embedded ? '/#/erfassen?typ=idee' : '/#/erfassen')
  }
  if (!embedded) return
  try {
    const { title = '', text = '', url = '', error = '' } = JSON.parse(embedded.textContent ?? '{}')
    shareError.value = error
    const link = webLink(url.trim()) ?? webLink(text.trim().split(/\s+/).at(-1) ?? '')
    quickDraft.source = link?.href ?? ''
    const note = text.trim()
    const tail = note.split(/\s+/).at(-1) ?? ''
    const withoutSource = link && webLink(tail)?.href === link.href ? note.slice(0, -tail.length).trim() : note
    quickDraft.body = withoutSource || (link && webLink(title.trim())?.href === link.href ? '' : title.trim())
    if (!quickDraft.source && url && !quickDraft.body) shareError.value = 'Dieser Link kann nicht übernommen werden.'
    sharedDraft.value = !shareError.value && !!(quickDraft.body || quickDraft.source)
  } catch {
    shareError.value = 'Der geteilte Inhalt konnte nicht gelesen werden.'
  } finally {
    embedded.remove()
  }
}

watch(captureOwner, (next, previous) => {
  if (!previous || next === previous || sharedDraft.value) return
  quickDraft.body = ''
  quickDraft.source = ''
})
