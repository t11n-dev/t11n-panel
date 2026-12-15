<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { NButton, NCard, NDrawer, NDrawerContent, NInput, NSkeleton } from 'naive-ui'
import { Rocket, Plus, Search, GitBranch, Cpu, MemoryStick, RefreshCw } from 'lucide-vue-next'
import PageHeader from '../components/PageHeader.vue'
import StatusBadge from '../components/StatusBadge.vue'
import EmptyState from '../components/EmptyState.vue'
import RuntimeBadge from '../components/RuntimeBadge.vue'
import AppForm from '../components/AppForm.vue'
import { get, post, formatBytes, timeAgo } from '../api'
import type { AppItem, AppSpec } from '../types'
import { emptyApp } from '../types'
import { useUi } from '../composables/ui'
import { follow } from '../tasks'
import type { TaskRef } from '../tasks'
import { t, locale } from '../i18n'

const router = useRouter()
const { run, message } = useUi()
const list = ref<AppItem[] | null>(null)
const filter = ref('')
const creating = ref(false)
const saving = ref(false)
const spec = ref<AppSpec>(emptyApp())

async function load() {
  list.value = (await get<AppItem[]>('/apps').catch(() => list.value)) ?? []
}
let timer: number | undefined
onMounted(() => {
  load()
  timer = window.setInterval(() => document.visibilityState === 'visible' && load(), 10000)
})
onUnmounted(() => clearInterval(timer))

const shown = computed(() => (list.value ?? []).filter((a) => a.spec.name.includes(filter.value.trim().toLowerCase())))

function openCreate() {
  spec.value = emptyApp()
  creating.value = true
}
async function create() {
  saving.value = true
  const res = await run(() => post<{ ok: boolean; task?: TaskRef }>('/apps', spec.value))
  saving.value = false
  if (!res) return
  creating.value = false
  message.success(t('apps.created'))
  const name = spec.value.name
  if (res.task) follow(res.task)
  router.push(`/apps/${name}`)
}
const repoShort = (r: string) => r.replace(/^(https?:\/\/|git@)/, '').replace(/\.git$/, '').replace(':', '/')
</script>

<template>
  <div class="page">
    <PageHeader :title="t('nav.apps')" :subtitle="t('apps.subtitle')" :icon="Rocket">
      <n-input v-model:value="filter" :placeholder="t('common.search')" clearable style="width: 200px">
        <template #prefix><Search :size="15" /></template>
      </n-input>
      <n-button quaternary @click="load"><RefreshCw :size="16" /></n-button>
      <n-button type="primary" @click="openCreate"><Plus :size="16" style="margin-right: 6px" />{{ t('apps.new') }}</n-button>
    </PageHeader>

    <div v-if="list === null" class="cards">
      <n-card v-for="i in 3" :key="i"><n-skeleton text :repeat="3" /></n-card>
    </div>
    <n-card v-else-if="!list.length">
      <EmptyState :icon="Rocket" :title="t('apps.emptyTitle')" :description="t('apps.emptyDesc')">
        <n-button type="primary" @click="openCreate"><Plus :size="16" style="margin-right: 6px" />{{ t('apps.new') }}</n-button>
      </EmptyState>
    </n-card>
    <div v-else class="cards">
      <n-card v-for="a in shown" :key="a.spec.name" class="hover-card" @click="router.push(`/apps/${a.spec.name}`)">
        <div class="row-between">
          <div class="row" style="min-width: 0">
            <RuntimeBadge :name="a.spec.runtime" />
            <div class="grow">
              <div class="app-name truncate">{{ a.spec.name }}</div>
              <div class="muted small">{{ a.spec.runtime === 'none' ? t('runtime.none') : `${t('runtime.' + a.spec.runtime, {}, a.spec.runtime)} ${a.spec.version}` }}</div>
            </div>
          </div>
          <StatusBadge :state="a.status?.state ?? 'inactive'" />
        </div>
        <div class="meta">
          <span v-if="a.spec.repo" class="truncate"><GitBranch :size="14" />{{ repoShort(a.spec.repo) }}<b>@{{ a.spec.branch || 'main' }}</b></span>
          <span v-else class="muted">{{ t('apps.manual') }}</span>
        </div>
        <div class="foot muted small">
          <span v-if="a.spec.port">:{{ a.spec.port }}</span>
          <span v-if="a.status?.memory"><MemoryStick :size="13" />{{ formatBytes(a.status.memory) }}</span>
          <span v-if="a.status?.pid"><Cpu :size="13" />PID {{ a.status.pid }}</span>
          <span class="grow" style="text-align: right">{{ timeAgo(a.updated_at, locale) }}</span>
        </div>
      </n-card>
    </div>

    <n-drawer v-model:show="creating" :width="560" placement="right">
      <n-drawer-content :title="t('apps.new')" closable>
        <AppForm v-model="spec" />
        <template #footer>
          <div class="row">
            <n-button @click="creating = false">{{ t('common.cancel') }}</n-button>
            <n-button type="primary" :loading="saving" @click="create">{{ spec.repo ? t('apps.createDeploy') : t('apps.create') }}</n-button>
          </div>
        </template>
      </n-drawer-content>
    </n-drawer>
  </div>
</template>

<style scoped>
.app-name {
  font-weight: 650;
  font-size: 15.5px;
}
.meta {
  margin: 16px 0 12px;
  font-size: 13px;
}
.meta span {
  display: flex;
  align-items: center;
  gap: 6px;
}
.meta b {
  font-weight: 500;
  color: var(--muted);
}
.foot {
  display: flex;
  gap: 14px;
  padding-top: 12px;
  border-top: 1px solid var(--border);
}
.foot span {
  display: inline-flex;
  align-items: center;
  gap: 5px;
}
</style>
