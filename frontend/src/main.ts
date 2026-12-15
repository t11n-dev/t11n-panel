import { createApp } from 'vue'
import { createRouter, createWebHistory } from 'vue-router'
import App from './App.vue'
import { fetchMe } from './api'
import { session } from './session'

const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: '/login', component: () => import('./views/Login.vue'), meta: { public: true } },
    {
      path: '/',
      component: () => import('./views/Layout.vue'),
      children: [
        { path: '', component: () => import('./views/Dashboard.vue') },
        { path: 'runtimes', component: () => import('./views/Runtimes.vue') },
      ],
    },
    { path: '/:pathMatch(.*)*', redirect: '/' },
  ],
})

router.beforeEach(async (to) => {
  if (!session.checked) {
    session.user = (await fetchMe())?.username ?? null
    session.checked = true
  }
  if (!to.meta.public && !session.user) return '/login'
  if (to.path === '/login' && session.user) return '/'
})

createApp(App).use(router).mount('#app')
