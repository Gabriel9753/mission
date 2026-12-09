import { AudioLines, Inbox, ListChecks, NotebookPen, Timer } from '@lucide/vue'

export const focusModuleOptions = {
  notes: { label: 'Aufgabennotiz', icon: NotebookPen },
  audio: { label: 'Audio', icon: AudioLines },
  pomodoro: { label: 'Pomodoro', icon: Timer },
  checklist: { label: 'Checkliste', icon: ListChecks },
  capture: { label: 'Schnellerfassung', icon: Inbox },
}

export type FocusModulePreference = { id: keyof typeof focusModuleOptions; visible: boolean }

export function focusModulePreferences(saved?: readonly FocusModulePreference[]) {
  if (saved) return saved.map(module => ({ ...module }))
  return (Object.keys(focusModuleOptions) as FocusModulePreference['id'][]).map(id => ({ id, visible: true }))
}
