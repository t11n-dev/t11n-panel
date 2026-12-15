<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { NButton, NButtonGroup, NCard, NTabs, NTabPane, NDataTable, NTag, NSpin, NAlert, NSwitch, NInput, NModal, NCheckbox } from 'naive-ui'
import type { DataTableColumns } from 'naive-ui'
import { Play, Square, RotateCw, Rocket, ArrowLeft, Trash2, Undo2, KeyRound, Webhook, RefreshCw, GitCommit, Globe } from 'lucide-vue-next'
import { h } from 'vue'
import PageHeader from '../components/PageHeader.vue'
import StatusBadge from '../components/StatusBadge.vue'
import RuntimeBadge from '../components/RuntimeBadge.vue'
import LogViewer from '../components/LogViewer.vue'
import CopyField from '../components/CopyField.vue'
import KeyValueEditor from '../components/KeyValueEditor.vue'
import AppForm from '../components/AppForm.vue'
import { get, post, put, del, stream, formatBytes, formatDate, timeAgo, toMs } from '../api'
import type { AppItem, AppSpec, Deploy, Release } from '../types'
import { useUi } from '../composables/ui'
import { follow } from '../tasks'
import type { TaskRef } from '../tasks'
import { t, locale } from '../i18n'

const props = defineProps<{ name: string }>()
const router = useRouter()
const { run, confirm, message } = useUi()

const app = ref<AppItem>()
const releases = ref<Release[]>([])
const deploys = ref<Deploy[]>([])
const tab = ref('overview')
const busy = ref('')
const edit = ref<AppSpec>()

async function load() {
  const r = await get<{ app: AppItem; releases: Release[] | null }>(`/apps/${props.name}`).catch(() => null)
  if (!r) return router.replace('/apps')
  app.value = r.app
  releases.value = r.releases ?? []
  if (!edit.value) edit.value = JSON.parse(JSON.stringify(r.app.spec))
}
async function loadDeploys() {
  deploys.value = await get<Deploy[]>(`/apps/${props.name}/deploys`).catch(() => [])
}
let timer: number | undefined
onMounted(() => {
  load()
  loadDeploys()
  timer = window.setInterval(() => document.visibilityState === 'visible' && load(), 8000)
})
onUnmounted(() => {
  clearInterval(timer)
  stopLogs?.()
})

const state = computed(() => app.value?.status?.state ?? 'inactive')
const running = computed(() => state.value === 'active')

async function control(action: string) {
  busy.value = action
  await run(() => post(`/apps/${props.name}/control/${action}`), t('apps.done.' + action))
  busy.value = ''
  load()
}
async function deploy() {
  const ref_ = await run(() => post<TaskRef>(`/apps/${props.name}/deploy`))
  if (!ref_) return
  await follow(ref_)
  load()
  loadDeploys()
}
async function rollback(rel: Release) {
  if (!(await confirm({ title: t('apps.rollbackTitle'), content: t('apps.rollbackConfirm', { r: rel.name }) }))) return
  await run(() => post(`/apps/${props.name}/rollback`, { release: rel.name }), t('apps.rolledBack'))
  load()
}

// --- logs ---------------------------------------------------------------------
const logLines = ref<string[]>([])
const live = ref(true)
let stopLogs: (() => void) | null = null
function startLogs() {
  stopLogs?.()
  logLines.value = []
  if (live.value) {
    stopLogs = stream(`/apps/${props.name}/logs/stream`, (l) => {
      logLines.value.push(l)
      if (logLines.value.length > 3000) logLines.value.splice(0, 500)
    })
  } else {
    get<string[]>(`/apps/${props.name}/logs?lines=500`).then((l) => (logLines.value = l)).catch(() => {})
  }
}
watch([tab, live], ([tb]) => {
  if (tb === 'logs') startLogs()
  else {
    stopLogs?.()
    stopLogs = null
  }
})

// --- deploy history ------------------------------------------------------------
const deployLog = ref<{ open: boolean; lines: string[]; title: string }>({ open: false, lines: [], title: '' })
async function showDeploy(d: Deploy) {
  if (d.status === 'running' && d.task_id) return follow({ id: d.task_id, title: `Deploy ${props.name}`, status: 'running' })
  const full = await get<Deploy>(`/apps/${props.name}/deploys/${d.id}`).catch(() => null)
  deployLog.value = { open: true, lines: (full?.log ?? '').split('\n'), title: `#${d.id} · ${formatDate(d.started_at)}` }
}
const deployCols = computed<DataTableColumns<Deploy>>(() => [
  { title: '#', key: 'id', width: 70 },
  { title: t('common.status'), key: 'status', width: 130, render: (d) => h(StatusBadge, { state: d.status }) },
  { title: t('apps.trigger'), key: 'trigger', width: 120, render: (d) => h(NTag, { size: 'small', bordered: false }, () => t('apps.trig.' + d.trigger, {}, d.trigger)) },
  { title: t('apps.started'), key: 'started_at', render: (d) => timeAgo(d.started_at, locale.value) },
  {
    title: t('apps.duration'), key: 'finished_at', width: 110,
    render: (d) => (d.finished_at ? Math.max(1, Math.round((toMs(d.finished_at) - toMs(d.started_at)) / 1000)) + 's' : '…'),
  },
  { title: '', key: 'x', width: 90, render: (d) => h(NButton, { size: 'small', quaternary: true, onClick: () => showDeploy(d) }, () => t('apps.viewLog')) },
])

// --- env & settings ----------------------------------------------------------------
async function save(redeploy = false) {
  if (!edit.value) return
  busy.value = 'save'
  const ok = await run(() => put(`/apps/${props.name}`, edit.value), t('common.saved'))
  busy.value = ''
  if (ok === undefined) return
  await load()
  if (redeploy && app.value?.spec.repo) deploy()
}

// --- deploy key & webhook -------------------------------------------------------------
const deployKey = ref('')
async function loadKey() {
  const r = await run(() => get<{ key: string }>(`/apps/${props.name}/deploy-key`))
  if (r) deployKey.value = r.key
}
async function rotateWebhook() {
  if (!(await confirm({ title: t('apps.rotateTitle'), content: t('apps.rotateConfirm') }))) return
  await run(() => post(`/apps/${props.name}/webhook/rotate`), t('apps.rotated'))
  load()
}

// --- delete ----------------------------------------------------------------------------
const delOpen = ref(false)
const purge = ref(true)
const delConfirm = ref('')
async function remove() {
  busy.value = 'delete'
  const ok = await run(() => del(`/apps/${props.name}?purge=${purge.value ? 1 : 0}`), t('apps.deleted'))
  busy.value = ''
  if (ok !== undefined) router.replace('/apps')
}
</script>

<template>
  <div class="page" v-if="app">
    <n-button text class="back" @click="router.push('/apps')"><ArrowLeft :size="16" />{{ t('nav.apps') }}</n-button>
    <PageHeader :title="app.spec.name">
      <template #meta>
        <div class="row small" style="margin-top: 6px; gap: 12px; flex-wrap: wrap">
          <StatusBadge :state="state" />
          <span class="row muted" style="gap: 6px"><RuntimeBadge :name="app.spec.runtime" :size="18" />{{ app.spec.runtime === 'none' ? t('runtime.none') : app.spec.runtime + ' ' + app.spec.version }}</span>
          <span v-if="app.spec.port" class="muted mono">127.0.0.1:{{ app.spec.port }}</span>
        </div>
      </template>
      <n-button-group>
        <n-button v-if="!running" :loading="busy === 'start'" @click="control('start')"><Play :size="15" style="margin-right: 6px" />{{ t('common.start') }}</n-button>
        <n-button v-else :loading="busy === 'stop'" @click="control('stop')"><Square :size="14" style="margin-right: 6px" />{{ t('common.stop') }}</n-button>
        <n-button :loading="busy === 'restart'" @click="control('restart')"><RotateCw :size="15" style="margin-right: 6px" />{{ t('common.restart') }}</n-button>
      </n-button-group>
      <n-button v-if="app.spec.repo" type="primary" @click="deploy"><Rocket :size="15" style="margin-right: 6px" />{{ t('apps.deploy') }}</n-button>
    </PageHeader>

    <n-tabs v-model:value="tab" type="line" animated>
      <n-tab-pane name="overview" :tab="t('apps.tab.overview')">
        <div class="grid grid-4" style="margin-bottom: 16px">
          <n-card size="small"><div class="label">{{ t('common.status') }}</div><div class="stat">{{ t('state.' + state, {}, state) }}</div><div class="muted small">{{ app.status?.sub }}</div></n-card>
          <n-card size="small"><div class="label">{{ t('dash.memory') }}</div><div class="stat">{{ app.status?.memory ? formatBytes(app.status.memory) : '—' }}</div><div class="muted small">{{ app.spec.memory_mb ? t('apps.limitOf', { v: app.spec.memory_mb + ' MB' }) : t('apps.noLimit') }}</div></n-card>
          <n-card size="small"><div class="label">{{ t('apps.uptime') }}</div><div class="stat">{{ running && app.status?.since ? timeAgo(app.status.since, locale) : '—' }}</div><div class="muted small">PID {{ app.status?.pid || '—' }}</div></n-card>
          <n-card size="small"><div class="label">{{ t('apps.restarts') }}</div><div class="stat">{{ app.status?.restarts ?? 0 }}</div><div class="muted small">{{ t('apps.autoRestart') }}</div></n-card>
        </div>

        <div class="grid grid-2">
          <n-card :title="t('apps.releases')">
            <template #header-extra><GitCommit :size="16" class="muted" /></template>
            <div v-if="!releases.length" class="muted small">{{ app.spec.repo ? t('apps.noReleases') : t('apps.manualHint', { path: `/srv/apps/${app.spec.name}/current` }) }}</div>
            <div v-for="r in releases" :key="r.name" class="release">
              <div class="grow">
                <div class="row" style="gap: 8px"><span class="mono">{{ r.name }}</span><n-tag v-if="r.current" size="small" type="success" :bordered="false">{{ t('apps.current') }}</n-tag></div>
                <div class="muted small mono">{{ r.commit ? r.commit.slice(0, 10) : '' }} · {{ timeAgo(r.created, locale) }}</div>
              </div>
              <n-button v-if="!r.current" size="small" secondary @click="rollback(r)"><Undo2 :size="14" style="margin-right: 6px" />{{ t('apps.rollback') }}</n-button>
            </div>
          </n-card>
          <div class="stack" style="gap: 16px">
            <n-card v-if="app.spec.repo" :title="t('apps.webhook')">
              <template #header-extra><n-button size="small" quaternary @click="rotateWebhook"><RefreshCw :size="14" /></n-button></template>
              <p class="muted small" style="margin-top: 0">{{ t('apps.webhookHint', { branch: app.spec.branch || 'main' }) }}</p>
              <CopyField v-if="app.webhook" :value="app.webhook" secret />
            </n-card>
            <n-card v-if="app.spec.repo" :title="t('apps.deployKey')">
              <template #header-extra><KeyRound :size="16" class="muted" /></template>
              <p class="muted small" style="margin-top: 0">{{ t('apps.deployKeyHint') }}</p>
              <CopyField v-if="deployKey" :value="deployKey" />
              <n-button v-else secondary @click="loadKey">{{ t('apps.showKey') }}</n-button>
            </n-card>
            <n-card :title="t('apps.domain')">
              <template #header-extra><Globe :size="16" class="muted" /></template>
              <p class="muted small" style="margin-top: 0">{{ t('apps.domainHint') }}</p>
              <n-button secondary :disabled="!app.spec.port" @click="router.push({ path: '/sites', query: { new: '1', upstream: `127.0.0.1:${app.spec.port}`, name: app.spec.name } })">{{ t('apps.addDomain') }}</n-button>
            </n-card>
          </div>
        </div>
      </n-tab-pane>

      <n-tab-pane name="deploys" :tab="t('apps.tab.deploys')">
        <n-card>
          <template #header-extra><n-button quaternary size="small" @click="loadDeploys"><RefreshCw :size="15" /></n-button></template>
          <n-data-table :columns="deployCols" :data="deploys" :bordered="false" />
        </n-card>
      </n-tab-pane>

      <n-tab-pane name="logs" :tab="t('apps.tab.logs')">
        <n-card>
          <div class="row-between" style="margin-bottom: 12px">
            <div class="row"><n-switch v-model:value="live" size="small" /><span class="small">{{ t('apps.liveLogs') }}</span><n-spin v-if="live" :size="12" /></div>
            <n-button size="small" quaternary @click="startLogs"><RefreshCw :size="14" /></n-button>
          </div>
          <LogViewer :lines="logLines" height="calc(100vh - 330px)" />
        </n-card>
      </n-tab-pane>

      <n-tab-pane name="env" :tab="t('apps.tab.env')">
        <n-card v-if="edit">
          <p class="muted small" style="margin-top: 0">{{ t('apps.envHint') }}</p>
          <KeyValueEditor v-model="edit.env" />
          <div class="row" style="margin-top: 18px">
            <n-button type="primary" :loading="busy === 'save'" @click="save(false)">{{ t('apps.saveRestart') }}</n-button>
          </div>
        </n-card>
      </n-tab-pane>

      <n-tab-pane name="settings" :tab="t('apps.tab.settings')">
        <div class="grid" style="grid-template-columns: minmax(0, 640px)">
          <n-card v-if="edit">
            <AppForm v-model="edit" editing hide-env />
            <div class="row" style="margin-top: 20px">
              <n-button type="primary" :loading="busy === 'save'" @click="save(false)">{{ t('common.save') }}</n-button>
              <n-button v-if="edit.repo" @click="save(true)">{{ t('apps.saveDeploy') }}</n-button>
            </div>
          </n-card>
          <n-card class="danger">
            <div class="row-between">
              <div><b>{{ t('apps.deleteTitle') }}</b><div class="muted small">{{ t('apps.deleteHint') }}</div></div>
              <n-button type="error" ghost @click="delOpen = true; delConfirm = ''"><Trash2 :size="15" style="margin-right: 6px" />{{ t('common.delete') }}</n-button>
            </div>
          </n-card>
        </div>
      </n-tab-pane>
    </n-tabs>

    <n-modal v-model:show="deployLog.open" preset="card" :title="deployLog.title" style="max-width: 900px" :bordered="false">
      <LogViewer :lines="deployLog.lines" height="60vh" />
    </n-modal>

    <n-modal v-model:show="delOpen" preset="card" :title="t('apps.deleteTitle')" style="max-width: 460px" :bordered="false">
      <n-alert type="error" :show-icon="false" style="margin-bottom: 14px">{{ t('apps.deleteWarn') }}</n-alert>
      <n-checkbox v-model:checked="purge">{{ t('apps.purge') }}</n-checkbox>
      <p class="small">{{ t('common.typeToConfirm', { name: app.spec.name }) }}</p>
      <n-input v-model:value="delConfirm" :placeholder="app.spec.name" class="mono" />
      <template #footer>
        <n-button type="error" block :disabled="delConfirm !== app.spec.name" :loading="busy === 'delete'" @click="remove">{{ t('common.delete') }}</n-button>
      </template>
    </n-modal>
  </div>
  <div v-else class="page"><n-spin /></div>
</template>

<style scoped>
.back {
  margin-bottom: 12px;
  gap: 6px;
  color: var(--muted);
}
.back :deep(.n-button__content) {
  gap: 6px;
}
.stat {
  font-size: 20px;
  font-weight: 700;
  margin: 4px 0 2px;
}
.release {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 10px 0;
  border-bottom: 1px solid var(--border);
}
.release:last-child {
  border-bottom: none;
}
.danger {
  border-color: color-mix(in srgb, #ef4444 35%, var(--border)) !important;
}
</style>
