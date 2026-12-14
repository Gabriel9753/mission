import { ref, shallowRef, watch } from 'vue'
import { sessionVersion } from './session'

export type Reflection = { wins: string; obstacles: string; nextSteps: string }
export type ReflectionDraft = { text: Reflection; stored: Reflection; saving: boolean; saved: boolean; error: string }

function emptySession() {
  return {
    idea: ref(''),
    ideaTitle: ref(''),
    focusCapture: ref(''),
    ideaFiles: shallowRef<File[]>([]),
    titles: ref<Record<string, string>>({}),
    reflections: new Map<string, ReflectionDraft>(),
  }
}

let session = emptySession()
watch(sessionVersion, () => { session = emptySession() }, { flush: 'sync' })

export function editingSession() {
  return session
}
