<script setup lang="ts">
import { computed } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { NLayout, NLayoutSider, NLayoutHeader, NLayoutContent, NMenu, NButton, NSpace, NText, NSelect } from 'naive-ui'
import type { MenuOption } from 'naive-ui'
import { logout } from '../api'
import { session } from '../session'
import { t, locale, locales, setLocale } from '../i18n'

const route = useRoute()
const router = useRouter()

// Re-computed on locale change. Next: Apps, Websites, Databases, Docker, Files, Terminal, Firewall, Cron
const menu = computed<MenuOption[]>(() => [
  { label: t('nav.overview'), key: '/' },
  { label: t('nav.runtimes'), key: '/runtimes' },
])
const active = computed(() => route.path)

async function doLogout() {
  await logout().catch(() => {})
  session.user = null
  router.replace('/login')
}
</script>

<template>
  <n-layout has-sider style="height: 100%">
    <n-layout-sider bordered :width="200" collapse-mode="width" :collapsed-width="0" show-trigger="bar">
      <div class="brand">t11n</div>
      <n-menu :options="menu" :value="active" @update:value="(k: string) => router.push(k)" />
    </n-layout-sider>
    <n-layout>
      <n-layout-header bordered class="header">
        <n-space align="center" justify="end">
          <n-select size="small" :value="locale" :options="locales" style="width: 120px" @update:value="setLocale" />
          <n-text depth="3">{{ session.user }}</n-text>
          <n-button size="small" quaternary @click="doLogout">{{ t('nav.logout') }}</n-button>
        </n-space>
      </n-layout-header>
      <n-layout-content content-style="padding: 20px">
        <router-view />
      </n-layout-content>
    </n-layout>
  </n-layout>
</template>

<style scoped>
.brand {
  font-weight: 700;
  font-size: 18px;
  padding: 16px 24px;
}
.header {
  padding: 10px 20px;
}
</style>
