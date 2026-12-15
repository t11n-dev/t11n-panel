<script setup lang="ts">
import { computed, h, onMounted, onUnmounted, ref, watch } from 'vue'
import type { Component } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import {
  NLayout, NLayoutSider, NLayoutContent, NMenu, NButton, NDropdown, NPopover, NBadge, NSpin, NModal, NForm,
  NFormItem, NInput, NTooltip, useMessage,
} from 'naive-ui'
import type { MenuOption } from 'naive-ui'
import {
  LayoutDashboard, Rocket, Globe, Database, Container, Cpu, FolderOpen, SquareTerminal, Activity, Shield, Clock,
  Archive, Settings, Sun, Moon, Monitor, Languages, LogOut, KeyRound, ListChecks, CircleCheck, CircleX, PanelLeft,
  ArrowUpCircle, Store, Link2, Mail, Users,
} from 'lucide-vue-next'
import AppLogo from '../components/AppLogo.vue'
import { get, logout, post, newerVersion, ApiError } from '../api'
import { session } from '../session'
import { t, locale, locales, setLocale } from '../i18n'
import { themeMode, setThemeMode } from '../theme'
import { taskState, refreshRecent, follow } from '../tasks'
import type { TaskRef } from '../tasks'

const route = useRoute()
const router = useRouter()
const message = useMessage()
const collapsed = ref(window.innerWidth < 900)

const icon = (c: Component) => () => h(c, { size: 18 })
const link = (to: string, label: string, c: Component): MenuOption => ({
  key: to,
  icon: icon(c),
  label: () => h(RouterLink, { to }, { default: () => label }),
})

const menu = computed<MenuOption[]>(() => [
  link('/', t('nav.dashboard'), LayoutDashboard),
  link('/store', t('nav.store'), Store),
  { type: 'group', key: 'g-deploy', label: t('nav.group.deploy'), children: [
    link('/apps', t('nav.apps'), Rocket),
    link('/sites', t('nav.sites'), Globe),
    link('/domains', t('nav.domains'), Link2),
    link('/databases', t('nav.databases'), Database),
    link('/mail', t('nav.mail'), Mail),
    link('/docker', t('nav.docker'), Container),
  ] },
  { type: 'group', key: 'g-server', label: t('nav.group.server'), children: [
    link('/runtimes', t('nav.runtimes'), Cpu),
    link('/files', t('nav.files'), FolderOpen),
    link('/terminal', t('nav.terminal'), SquareTerminal),
    link('/services', t('nav.services'), Activity),
  ] },
  { type: 'group', key: 'g-ops', label: t('nav.group.ops'), children: [
    link('/users', t('nav.users'), Users),
    link('/firewall', t('nav.firewall'), Shield),
    link('/cron', t('nav.cron'), Clock),
    link('/backups', t('nav.backups'), Archive),
    link('/settings', t('nav.settings'), Settings),
  ] },
])

const active = computed(() => {
  const p = route.path
  if (p === '/') return '/'
  return '/' + p.split('/')[1]
})

// --- running tasks indicator ----------------------------------------------
const running = computed(() => taskState.recent.filter((x) => x.status === 'running').length)
let poll: number | undefined
onMounted(() => {
  refreshRecent()
  poll = window.setInterval(() => running.value > 0 && refreshRecent(), 4000)
  checkUpdate()
})
onUnmounted(() => clearInterval(poll))
watch(() => route.path, () => window.innerWidth < 900 && (collapsed.value = true))

// --- update badge ------------------------------------------------------------
const latest = ref('')
async function checkUpdate() {
  try {
    const r = await get<{ current: string; latest: { tag: string } }>('/update')
    if (newerVersion(r.latest?.tag, r.current)) latest.value = r.latest.tag
  } catch {
    /* offline is fine */
  }
}

// --- user menu ----------------------------------------------------------------
const themeIcon = computed(() => ({ light: Sun, dark: Moon, auto: Monitor })[themeMode.value])
function cycleTheme() {
  setThemeMode(themeMode.value === 'dark' ? 'light' : themeMode.value === 'light' ? 'auto' : 'dark')
}
const userMenu = computed(() => [
  { key: 'password', label: t('account.changePassword'), icon: icon(KeyRound) },
  { key: 'settings', label: t('nav.settings'), icon: icon(Settings) },
  { type: 'divider', key: 'd' },
  { key: 'logout', label: t('nav.logout'), icon: icon(LogOut) },
])
async function onUserMenu(key: string) {
  if (key === 'logout') {
    await logout().catch(() => {})
    session.user = null
    router.replace('/login')
  } else if (key === 'settings') router.push('/settings')
  else if (key === 'password') pw.value = { open: true, current: '', next: '', confirm: '', loading: false }
}

const pw = ref({ open: false, current: '', next: '', confirm: '', loading: false })
async function changePassword() {
  if (pw.value.next.length < 10) return message.error(t('account.pwTooShort'))
  if (pw.value.next !== pw.value.confirm) return message.error(t('account.pwMismatch'))
  pw.value.loading = true
  try {
    await post('/auth/password', { current: pw.value.current, new: pw.value.next })
    message.success(t('account.pwChanged'))
    pw.value.open = false
  } catch (e) {
    message.error((e as ApiError).message)
  } finally {
    pw.value.loading = false
  }
}

function openTask(x: TaskRef) {
  follow(x)
}
</script>

<template>
  <n-layout has-sider position="absolute">
    <n-layout-sider
      bordered
      collapse-mode="width"
      :collapsed-width="0"
      :width="236"
      :collapsed="collapsed"
      :native-scrollbar="false"
      class="sider"
    >
      <div class="brand"><RouterLink to="/"><AppLogo :size="30" /></RouterLink></div>
      <n-menu :options="menu" :value="active" :indent="16" :root-indent="14" />
      <div class="sider-foot">
        <RouterLink v-if="latest" to="/settings?tab=panel" class="update">
          <ArrowUpCircle :size="16" /> {{ t('update.available', { v: latest }) }}
        </RouterLink>
        <div class="muted small">T11N Panel {{ session.version || 'dev' }}</div>
      </div>
    </n-layout-sider>

    <n-layout :native-scrollbar="false" content-style="min-height: 100%; display: flex; flex-direction: column">
      <header class="topbar">
        <n-button quaternary circle @click="collapsed = !collapsed"><PanelLeft :size="18" /></n-button>
        <div class="grow" />
        <n-popover trigger="click" placement="bottom-end" :width="340">
          <template #trigger>
            <n-button quaternary circle>
              <n-badge :value="running" :show="running > 0" :offset="[2, -2]">
                <n-spin v-if="running" :size="16" />
                <ListChecks v-else :size="18" />
              </n-badge>
            </n-button>
          </template>
          <div class="label" style="margin-bottom: 8px">{{ t('task.recent') }}</div>
          <div v-if="!taskState.recent.length" class="muted small">{{ t('task.none') }}</div>
          <div v-for="x in taskState.recent.slice(0, 8)" :key="x.id" class="task-row" @click="openTask(x)">
            <n-spin v-if="x.status === 'running'" :size="14" />
            <CircleCheck v-else-if="x.status === 'success'" :size="16" color="#10b981" />
            <CircleX v-else :size="16" color="#ef4444" />
            <span class="truncate">{{ x.title }}</span>
          </div>
        </n-popover>
        <n-tooltip>
          <template #trigger>
            <n-button quaternary circle @click="cycleTheme"><component :is="themeIcon" :size="18" /></n-button>
          </template>
          {{ t('theme.' + themeMode) }}
        </n-tooltip>
        <n-dropdown :options="locales.map((l) => ({ key: l.value, label: l.label }))" :value="locale" @select="setLocale">
          <n-button quaternary circle><Languages :size="18" /></n-button>
        </n-dropdown>
        <n-dropdown :options="userMenu" placement="bottom-end" @select="onUserMenu">
          <n-button quaternary class="user">
            <span class="avatar">{{ (session.user ?? '?').slice(0, 1).toUpperCase() }}</span>
            {{ session.user }}
          </n-button>
        </n-dropdown>
      </header>
      <n-layout-content class="content">
        <router-view v-slot="{ Component }">
          <transition name="fade" mode="out-in">
            <keep-alive include="Terminal">
              <component :is="Component" :key="route.name === 'terminal' ? 'terminal' : route.path" />
            </keep-alive>
          </transition>
        </router-view>
      </n-layout-content>
    </n-layout>
  </n-layout>

  <n-modal v-model:show="pw.open" preset="card" :title="t('account.changePassword')" style="max-width: 440px" :bordered="false">
    <n-form @submit.prevent="changePassword">
      <n-form-item :label="t('account.currentPassword')">
        <n-input v-model:value="pw.current" type="password" show-password-on="click" autocomplete="current-password" />
      </n-form-item>
      <n-form-item :label="t('account.newPassword')">
        <n-input v-model:value="pw.next" type="password" show-password-on="click" autocomplete="new-password" />
      </n-form-item>
      <n-form-item :label="t('account.confirmPassword')">
        <n-input v-model:value="pw.confirm" type="password" show-password-on="click" autocomplete="new-password" />
      </n-form-item>
      <n-button type="primary" block attr-type="submit" :loading="pw.loading">{{ t('common.save') }}</n-button>
    </n-form>
  </n-modal>
</template>

<style scoped>
.sider :deep(.n-layout-sider-scroll-container) {
  display: flex;
  flex-direction: column;
}
.brand {
  padding: 18px 20px 14px;
}
.brand a {
  color: inherit;
  text-decoration: none;
}
.sider-foot {
  margin-top: auto;
  padding: 14px 20px 18px;
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.update {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 12.5px;
  font-weight: 600;
  color: #fff;
  text-decoration: none;
  padding: 8px 10px;
  border-radius: 10px;
  background: var(--brand-grad);
}
.topbar {
  position: sticky;
  top: 0;
  z-index: 10;
  display: flex;
  align-items: center;
  gap: 4px;
  height: 56px;
  padding: 0 16px;
  backdrop-filter: blur(12px);
  background: color-mix(in srgb, var(--bg) 80%, transparent);
  border-bottom: 1px solid var(--border);
}
.user {
  gap: 8px;
  margin-left: 4px;
}
.avatar {
  width: 26px;
  height: 26px;
  border-radius: 8px;
  display: inline-grid;
  place-items: center;
  background: var(--brand-grad);
  color: #fff;
  font-weight: 700;
  font-size: 13px;
  margin-right: 8px;
}
.content {
  flex: 1;
  background: transparent;
}
.task-row {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 7px 8px;
  border-radius: 8px;
  cursor: pointer;
  font-size: 13px;
}
.task-row:hover {
  background: var(--surface-2);
}
.fade-enter-active,
.fade-leave-active {
  transition:
    opacity 0.12s ease,
    transform 0.12s ease;
}
.fade-enter-from {
  opacity: 0;
  transform: translateY(4px);
}
.fade-leave-to {
  opacity: 0;
}
</style>
