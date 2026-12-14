import { createApp } from 'vue'
import { createRouter, createWebHashHistory } from 'vue-router'
import App from './app/App.vue'
import SignIn from './features/account/SignIn.vue'
import Planner from './features/planning/Planner.vue'
import Goals from './features/planning/Goals.vue'
import TimeLog from './features/time/TimeLog.vue'
import Review from './features/time/Review.vue'
import History from './features/library/History.vue'
import AccountLink from './features/account/AccountLink.vue'
import QuickCapture from './features/capture/QuickCapture.vue'
import WorkspaceSearch from './features/library/WorkspaceSearch.vue'
import { prepareCaptureRoute } from './features/capture/captureText'
import { startCaptureQueue } from './features/capture/captureQueue'
import { registerCaptureApp } from './features/capture/captureInstall'
import '@fontsource-variable/inter'
import '@fontsource-variable/atkinson-hyperlegible-next'
import '@fontsource-variable/atkinson-hyperlegible-next/wght-italic.css'
import './styles/style.css'
import './styles/interface.css'
import './styles/planning.css'
import './styles/profiles.css'
import './styles/capture.css'
import './styles/library.css'
import './features/focus/focus.css'
import './features/time/review.css'

prepareCaptureRoute()
startCaptureQueue()
registerCaptureApp()

const router = createRouter({
  history: createWebHashHistory(),
  scrollBehavior(to, from, savedPosition) {
    return savedPosition ?? (to.name !== from.name ? { top: 0 } : undefined)
  },
  routes: [
    { path: '/', name: 'home', component: Planner },
    { path: '/plan', name: 'plan', component: Planner },
    { path: '/inbox', name: 'inbox', component: Planner },
    { path: '/eingang', redirect: { name: 'inbox' } },
    { path: '/aktivitaeten', name: 'activities', component: () => import('./features/time/Activities.vue') },
    { path: '/ziele', name: 'goals', component: Goals },
    { path: '/fokus', name: 'focus', component: () => import('./features/focus/Focus.vue') },
    { path: '/logbuch', name: 'log', component: TimeLog },
    { path: '/kalender', redirect: { name: 'log' } },
    { path: '/rueckblick', name: 'review', component: Review },
    { path: '/ideen', name: 'ideas', component: () => import('./features/library/ideas/Ideas.vue') },
    { path: '/suche', name: 'search', component: WorkspaceSearch },
    { path: '/erfassen', name: 'capture', component: QuickCapture },
    { path: '/archiv', name: 'history', component: History },
    { path: '/konto', name: 'account', component: () => import('./features/account/Workspace.vue') },
    { path: '/anmelden', name: 'login', component: SignIn },
    { path: '/einladung/:token', name: 'invite', component: SignIn },
    { path: '/passwort-vergessen', name: 'password-request', component: AccountLink },
    { path: '/passwort-neu/:token', name: 'password-reset', component: AccountLink },
    { path: '/email-bestaetigen/:token', name: 'email-verify', component: AccountLink },
    { path: '/:pathMatch(.*)*', redirect: '/' },
  ],
})

createApp(App).use(router).mount('#app')
