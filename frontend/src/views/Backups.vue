<script setup lang="ts">
import { computed, h, onMounted, ref, watch } from 'vue'
import { NButton, NCard, NDataTable, NModal, NForm, NFormItem, NInput, NInputNumber, NSelect, NSwitch, NTag, NTabs, NTabPane, NAlert } from 'naive-ui'
import type { DataTableColumns } from 'naive-ui'
import { Archive, Plus, Download, RotateCcw, CloudUpload, Trash2, Cloud, CalendarClock } from 'lucide-vue-next'
import PageHeader from '../components/PageHeader.vue'
import EmptyState from '../components/EmptyState.vue'
import { get, post, put, del, download, formatBytes, formatDate, timeAgo, toMs } from '../api'
import type { AppItem, SiteItem } from '../types'
import { useUi } from '../composables/ui'
import { t, locale } from '../i18n'

interface Item { path: string; kind: string; name: string; size: number; created: string }
interface S3 { enabled: boolean; endpoint: string; region: string; bucket: string; prefix: string; access_key: string; secret_key: string }
interface Job { id: number; name: string; schedule: string; user: string; command: string; enabled: boolean }

const { run, task, confirm } = useUi()
const tab = ref('local')
const items = ref<Item[] | null>(null)
const s3 = ref<S3>({ enabled: false, endpoint: '', region: '', bucket: '', prefix: '', access_key: '', secret_key: '' })
const targets = ref<Record<string, string[]>>({ app: [], site: [], 'db-mariadb': [], 'db-postgresql': [] })
const schedules = ref<Job[]>([])

async function load() {
  items.value = (await get<Item[] | null>('/backups').catch(() => [])) ?? []
  get<Job[]>('/cron').then((j) => (schedules.value = j.filter((x) => x.command.includes('t11n backup')))).catch(() => {})
}
async function loadTargets() {
  const [apps, sites] = await Promise.all([get<AppItem[]>('/apps').catch(() => []), get<{ sites: SiteItem[] }>('/sites').catch(() => ({ sites: [] }))])
  targets.value.app = apps.map((a) => a.spec.name)
  targets.value.site = sites.sites.filter((s) => s.spec.type !== 'proxy').map((s) => s.spec.name)
  for (const e of ['mariadb', 'postgresql']) {
    const r = await get<{ databases: { name: string }[] }>(`/databases/${e}`).catch(() => null)
    targets.value['db-' + e] = r?.databases.map((d) => d.name) ?? []
  }
}
onMounted(async () => {
  load()
  loadTargets()
  s3.value = await get<S3>('/backups/s3').catch(() => s3.value)
})

const kinds = computed(() => [
  { label: t('backups.kind.app'), value: 'app' },
  { label: t('backups.kind.site'), value: 'site' },
  { label: 'MariaDB', value: 'db-mariadb' },
  { label: 'PostgreSQL', value: 'db-postgresql' },
])
const kindLabel = (k: string) => kinds.value.find((x) => x.value === k)?.label ?? k
const totalSize = computed(() => (items.value ?? []).reduce((s, i) => s + i.size, 0))

// --- create / schedule ------------------------------------------------------------------------
const createOpen = ref(false)
const form = ref({ kind: 'app', name: '', upload: false, keep: 7, schedule: false, cron: '0 3 * * *' })
watch(() => form.value.kind, () => (form.value.name = targets.value[form.value.kind]?.[0] ?? ''))
function openCreate(schedule = false) {
  form.value = { kind: 'app', name: targets.value.app[0] ?? '', upload: s3.value.enabled, keep: 7, schedule, cron: '0 3 * * *' }
  createOpen.value = true
}
async function create() {
  const f = form.value
  createOpen.value = false
  if (f.schedule) {
    const cmd = `/usr/local/bin/t11n backup -kind ${f.kind} -name ${f.name} -keep ${f.keep}${f.upload ? ' -upload' : ''}`
    await run(() => post('/cron', { name: `Backup ${f.kind} ${f.name}`, schedule: f.cron, user: 'root', command: cmd, enabled: true }), t('backups.scheduled'))
    load()
    return
  }
  await task(() => post('/backups', { kind: f.kind, name: f.name, upload: f.upload, keep: f.keep }), t('backups.created'))
  load()
}

async function restore(i: Item) {
  if (!(await confirm({ title: t('backups.restoreTitle'), content: t('backups.restoreConfirm', { n: `${kindLabel(i.kind)} ${i.name}`, d: formatDate(i.created) }), danger: true, ok: t('backups.restore') }))) return
  await task(() => post('/backups/restore', { path: i.path }), t('backups.restored'))
}
async function remove(i: Item) {
  if (!(await confirm({ title: t('backups.deleteTitle'), content: i.path, danger: true }))) return
  await run(() => post('/backups/delete', { path: i.path }), t('common.deleted'))
  load()
}

const cols = computed<DataTableColumns<Item>>(() => [
  {
    title: t('backups.target'), key: 'name',
    render: (i) => h('div', { class: 'row', style: 'gap:10px' }, [h(NTag, { size: 'small', bordered: false, type: i.kind.startsWith('db') ? 'info' : i.kind === 'app' ? 'success' : 'warning' }, () => kindLabel(i.kind)), h('b', null, i.name)]),
  },
  { title: t('common.created'), key: 'created', width: 220, sorter: (a, b) => toMs(a.created) - toMs(b.created), defaultSortOrder: 'descend', render: (i) => h('div', null, [h('div', null, formatDate(i.created)), h('div', { class: 'muted small' }, timeAgo(i.created, locale.value))]) },
  { title: t('common.size'), key: 'size', width: 110, render: (i) => formatBytes(i.size) },
  {
    title: '', key: 'x', width: 190,
    render: (i) => h('div', { class: 'row', style: 'gap:2px;justify-content:flex-end' }, [
      h(NButton, { size: 'small', quaternary: true, title: t('files.download'), onClick: () => download(`/backups/download?path=${encodeURIComponent(i.path)}`) }, () => h(Download, { size: 15 })),
      h(NButton, { size: 'small', quaternary: true, title: t('backups.upload'), disabled: !s3.value.enabled, onClick: () => task(() => post('/backups/upload', { path: i.path }), t('backups.uploaded')) }, () => h(CloudUpload, { size: 15 })),
      h(NButton, { size: 'small', quaternary: true, title: t('backups.restore'), onClick: () => restore(i) }, () => h(RotateCcw, { size: 15 })),
      h(NButton, { size: 'small', quaternary: true, type: 'error', onClick: () => remove(i) }, () => h(Trash2, { size: 15 })),
    ]),
  },
])

async function saveS3() {
  await run(() => put('/backups/s3', s3.value), t('common.saved'))
  s3.value = await get<S3>('/backups/s3').catch(() => s3.value)
}
async function testS3() {
  await run(() => post('/backups/s3/test', s3.value), t('backups.s3ok'))
}
async function removeSchedule(j: Job) {
  if (!(await confirm({ title: t('cron.deleteTitle'), content: j.name, danger: true }))) return
  await run(() => del(`/cron/${j.id}`), t('common.deleted'))
  load()
}
</script>

<template>
  <div class="page">
    <PageHeader :title="t('nav.backups')" :subtitle="t('backups.subtitle')" :icon="Archive">
      <n-button @click="openCreate(true)"><CalendarClock :size="16" style="margin-right: 6px" />{{ t('backups.schedule') }}</n-button>
      <n-button type="primary" @click="openCreate(false)"><Plus :size="16" style="margin-right: 6px" />{{ t('backups.new') }}</n-button>
    </PageHeader>

    <div class="grid grid-3" style="margin-bottom: 16px">
      <n-card size="small"><div class="label">{{ t('backups.count') }}</div><div class="stat">{{ items?.length ?? '—' }}</div></n-card>
      <n-card size="small"><div class="label">{{ t('backups.used') }}</div><div class="stat">{{ formatBytes(totalSize) }}</div></n-card>
      <n-card size="small"><div class="label">{{ t('backups.offsite') }}</div><div class="stat row" style="gap: 8px"><Cloud :size="18" />{{ s3.enabled ? s3.bucket : t('backups.notConfigured') }}</div></n-card>
    </div>

    <n-tabs v-model:value="tab" type="line" animated>
      <n-tab-pane name="local" :tab="t('backups.local')">
        <n-card v-if="items && !items.length"><EmptyState :icon="Archive" :title="t('backups.emptyTitle')" :description="t('backups.emptyDesc')" /></n-card>
        <n-card v-else content-style="padding: 0"><n-data-table :columns="cols" :data="items ?? []" :loading="!items" :bordered="false" /></n-card>
      </n-tab-pane>
      <n-tab-pane name="schedules" :tab="`${t('backups.schedules')} (${schedules.length})`">
        <n-card>
          <div v-if="!schedules.length" class="muted small">{{ t('backups.noSchedules') }}</div>
          <div v-for="j in schedules" :key="j.id" class="sched">
            <CalendarClock :size="18" class="muted" />
            <div class="grow"><b>{{ j.name }}</b><div class="muted small mono">{{ j.schedule }} · {{ j.command }}</div></div>
            <n-tag size="small" :bordered="false" :type="j.enabled ? 'success' : 'default'">{{ j.enabled ? t('state.enabled') : t('state.disabled') }}</n-tag>
            <n-button size="small" quaternary type="error" @click="removeSchedule(j)"><Trash2 :size="15" /></n-button>
          </div>
        </n-card>
      </n-tab-pane>
      <n-tab-pane name="s3" :tab="t('backups.s3')">
        <n-card style="max-width: 680px">
          <p class="muted small" style="margin-top: 0">{{ t('backups.s3Hint') }}</p>
          <n-form label-placement="top" :show-feedback="false" class="stack" style="gap: 14px">
            <div class="row-between"><b>{{ t('backups.s3Enable') }}</b><n-switch v-model:value="s3.enabled" /></div>
            <div class="grid grid-2" style="gap: 12px">
              <n-form-item label="Endpoint"><n-input v-model:value="s3.endpoint" class="mono" placeholder="s3.amazonaws.com" /></n-form-item>
              <n-form-item label="Region"><n-input v-model:value="s3.region" class="mono" placeholder="auto / us-east-1" /></n-form-item>
              <n-form-item label="Bucket"><n-input v-model:value="s3.bucket" class="mono" /></n-form-item>
              <n-form-item :label="t('backups.prefix')"><n-input v-model:value="s3.prefix" class="mono" placeholder="t11n/" /></n-form-item>
              <n-form-item label="Access key"><n-input v-model:value="s3.access_key" class="mono" /></n-form-item>
              <n-form-item label="Secret key"><n-input v-model:value="s3.secret_key" type="password" show-password-on="click" class="mono" :placeholder="t('backups.secretKeep')" /></n-form-item>
            </div>
          </n-form>
          <div class="row" style="margin-top: 18px">
            <n-button type="primary" @click="saveS3">{{ t('common.save') }}</n-button>
            <n-button @click="testS3">{{ t('backups.test') }}</n-button>
          </div>
        </n-card>
      </n-tab-pane>
    </n-tabs>

    <n-modal v-model:show="createOpen" preset="card" :title="form.schedule ? t('backups.schedule') : t('backups.new')" style="max-width: 480px" :bordered="false">
      <n-form label-placement="top" :show-feedback="false" class="stack" style="gap: 14px">
        <n-form-item :label="t('backups.kindLabel')"><n-select v-model:value="form.kind" :options="kinds" /></n-form-item>
        <n-form-item :label="t('backups.target')">
          <n-select v-model:value="form.name" :options="(targets[form.kind] ?? []).map((n) => ({ label: n, value: n }))" filterable tag />
        </n-form-item>
        <n-form-item :label="t('backups.keep')"><n-input-number v-model:value="form.keep" :min="1" :max="365" /></n-form-item>
        <n-form-item v-if="form.schedule" :label="t('cron.schedule')"><n-input v-model:value="form.cron" class="mono" /></n-form-item>
        <div class="row-between"><span>{{ t('backups.uploadS3') }}</span><n-switch v-model:value="form.upload" :disabled="!s3.enabled" /></div>
        <n-alert v-if="!s3.enabled" type="info" :show-icon="false">{{ t('backups.s3Off') }}</n-alert>
      </n-form>
      <template #footer><n-button type="primary" block :disabled="!form.name" @click="create">{{ form.schedule ? t('common.save') : t('backups.runNow') }}</n-button></template>
    </n-modal>
  </div>
</template>

<style scoped>
.stat {
  font-size: 20px;
  font-weight: 700;
  margin-top: 4px;
}
.sched {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 10px 0;
  border-bottom: 1px solid var(--border);
}
.sched:last-child {
  border-bottom: none;
}
</style>
