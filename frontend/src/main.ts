import '@fontsource-variable/inter'
import '@fontsource-variable/jetbrains-mono'
import './style.css'

import { createApp } from 'vue'
import { createRouter, createWebHistory } from 'vue-router'
import App from './App.vue'
import { fetchMe, setUnauthorizedHandler } from './api'
import { session } from './session'

const routes = [
  { path: '/login', component: () => import('./views/Login.vue'), meta: { public: true } },
  {
    path: '/',
    component: () => import('./views/Layout.vue'),
    children: [
      { path: '', name: 'dashboard', component: () => import('./views/Dashboard.vue') },
      { path: 'apps', name: 'apps', component: () => import('./views/Apps.vue') },
      { path: 'apps/:name', name: 'app', component: () => import('./views/AppDetail.vue'), props: true },
      { path: 'store', name: 'store', component: () => import('./views/Store.vue') },
      { path: 'domains', name: 'domains', component: () => import('./views/Domains.vue') },
      { path: 'mail', name: 'mail', component: () => import('./views/Mail.vue') },
      { path: 'users', name: 'users', component: () => import('./views/Users.vue') },
      { path: 'sites', name: 'sites', component: () => import('./views/Sites.vue') },
      { path: 'databases', name: 'databases', component: () => import('./views/Databases.vue') },
      { path: 'docker', name: 'docker', component: () => import('./views/Docker.vue') },
      { path: 'runtimes', name: 'runtimes', component: () => import('./views/Runtimes.vue') },
      { path: 'files', name: 'files', component: () => import('./views/Files.vue') },
      { path: 'terminal', name: 'terminal', component: () => import('./views/Terminal.vue') },
      { path: 'services', name: 'services', component: () => import('./views/Services.vue') },
      { path: 'firewall', name: 'firewall', component: () => import('./views/Firewall.vue') },
      { path: 'cron', name: 'cron', component: () => import('./views/Cron.vue') },
      { path: 'backups', name: 'backups', component: () => import('./views/Backups.vue') },
      { path: 'settings', name: 'settings', component: () => import('./views/Settings.vue') },
    ],
  },
  { path: '/:pathMatch(.*)*', redirect: '/' },
]

const router = createRouter({ history: createWebHistory(), routes })

router.beforeEach(async (to) => {
  if (!session.checked) {
    const me = await fetchMe().catch(() => null)
    session.user = me?.username ?? null
    session.totp = !!me?.totp
    session.version = me?.version ?? ''
    session.checked = true
  }
  if (!to.meta.public && !session.user) return { path: '/login', query: to.fullPath !== '/' ? { next: to.fullPath } : {} }
  if (to.path === '/login' && session.user) return '/'
})

setUnauthorizedHandler(() => {
  session.user = null
  if (router.currentRoute.value.path !== '/login') router.replace('/login')
})

createApp(App).use(router).mount('#app')
