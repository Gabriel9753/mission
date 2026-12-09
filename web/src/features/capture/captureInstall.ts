import { shallowRef } from 'vue'

interface InstallPrompt extends Event {
  prompt(): Promise<{ outcome: 'accepted' | 'dismissed' }>
}

export const installPrompt = shallowRef<InstallPrompt>()

export function registerCaptureApp() {
  window.addEventListener('beforeinstallprompt', event => {
    event.preventDefault()
    installPrompt.value = event as InstallPrompt
  })
  window.addEventListener('appinstalled', () => { installPrompt.value = undefined })
  if (!import.meta.env.DEV && 'serviceWorker' in navigator && window.isSecureContext) {
    void navigator.serviceWorker.register('/sw.js').catch(() => { /* Quick capture can still run online. */ })
  }
}
