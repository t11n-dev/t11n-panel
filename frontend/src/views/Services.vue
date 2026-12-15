<script setup lang="ts">
import { computed, h, onMounted, ref, watch } from 'vue'
import { NButton, NCard, NDataTable, NTabs, NTabPane, NInput, NDropdown, NModal, NRadioGroup, NRadioButton, NTag } from 'naive-ui'
import type { DataTableColumns } from 'naive-ui'
import { Activity, Search, RefreshCw, MoreHorizontal, Skull } from 'lucide-vue-next'
import PageHeader from '../components/PageHeader.vue'
import StatusBadge from '../components/StatusBadge.vue'
import LogViewer from '../components/LogViewer.vue'
import { get, post, formatBytes } from '../api'
import { useUi } from '../composables/ui'
import { t } from '../i18n'

interface Svc { name: string; description: string; load: string; active: string; sub: string; enabled: string }
interface Proc { pid: number; name: string; user: string; cpu: number; mem: number; rss: number; cmd: string }
interface Port { port: number; addr: string; pid: number }

const { run, confirm } = useUi()
const tab = ref('services')
const svcs = ref<Svc[]>([])
const procs = ref<Proc[]>([])
const ports = ref<Port[]>([])
const loading = ref(false)
const filter = ref('')
const svcFilter = ref<'all' | 'running' | 'failed'>('running')

async function load() {
  loading.value = true
  if (tab.value === 'services') svcs.value = await get<Svc[]>('/services').catch(() => [])
  else if (tab.value === 'processes') procs.value = await get<Proc[]>('/system/processes').catch(() => [])
  else {
    const [p, pr] = await Promise.all([get<Port[]>('/system/ports').catch(() => []), get<Proc[]>('/system/processes').catch(() => [])])
    ports.value = p
    procs.value = pr
  }
  loading.value = false
}
onMounted(load)
watch(tab, load)

const f = computed(() => filter.value.trim().toLowerCase())
const shownSvcs = computed(() =>
  svcs.value.filter(
    (s) =>
      (svcFilter.value === 'all' || (svcFilter.value === 'running' ? s.sub === 'running' : s.active === 'failed')) &&
      (!f.value || s.name.toLowerCase().includes(f.value) || s.description.toLowerCase().includes(f.value)),
  ),
)
const failedCount = computed(() => svcs.value.filter((s) => s.active === 'failed').length)

async function svcAction(s: Svc, action: string) {
  if (action === 'logs') return showLogs(s)
  if (['stop', 'disable'].includes(action) && !(await confirm({ title: t('svc.confirmTitle', { a: t('common.' + action, {}, action) }), content: s.name }))) return
  await run(() => post(`/services/${s.name}/${action}`), t('common.done'))
  load()
}
const logs = ref<{ open: boolean; title: string; lines: string[] }>({ open: false, title: '', lines: [] })
async function showLogs(s: Svc) {
  const l = await run(() => get<string[]>(`/services/${s.name}/logs?lines=300`))
  if (l) logs.value = { open: true, title: s.name, lines: l }
}

const svcCols = computed<DataTableColumns<Svc>>(() => [
  { title: t('common.name'), key: 'name', render: (s) => h('div', null, [h('b', { class: 'mono' }, s.name.replace(/\.service$/, '')), h('div', { class: 'muted small truncate' }, s.description)]) },
  { title: t('common.status'), key: 'sub', width: 150, render: (s) => h(StatusBadge, { state: s.active === 'failed' ? 'failed' : s.sub, label: s.sub }) },
  { title: t('svc.boot'), key: 'enabled', width: 120, render: (s) => h(NTag, { size: 'small', bordered: false, type: s.enabled === 'enabled' ? 'success' : 'default' }, () => s.enabled || '—') },
  {
    title: '', key: 'x', width: 60,
    render: (s) => h(NDropdown, {
      trigger: 'click', placement: 'bottom-end',
      options: [
        { key: 'start', label: t('common.start'), disabled: s.sub === 'running' },
        { key: 'stop', label: t('common.stop'), disabled: s.sub !== 'running' },
        { key: 'restart', label: t('common.restart') },
        { key: 'reload', label: t('svc.reload') },
        { type: 'divider', key: 'd' },
        { key: s.enabled === 'enabled' ? 'disable' : 'enable', label: s.enabled === 'enabled' ? t('svc.disable') : t('svc.enable') },
        { key: 'logs', label: t('common.logs') },
      ],
      onSelect: (k: string) => svcAction(s, k),
    }, () => h(NButton, { quaternary: true, size: 'small' }, () => h(MoreHorizontal, { size: 16 }))),
  },
])

async function kill(p: Proc, signal: string) {
  if (!(await confirm({ title: t('svc.killTitle'), content: `${p.name} (PID ${p.pid}) — ${signal}`, danger: true, ok: t('svc.kill') }))) return
  await run(() => post(`/system/processes/${p.pid}/kill?signal=${signal}`), t('common.done'))
  load()
}
const shownProcs = computed(() => procs.value.filter((p) => !f.value || p.name.toLowerCase().includes(f.value) || p.cmd?.toLowerCase().includes(f.value) || String(p.pid) === f.value))
const procCols = computed<DataTableColumns<Proc>>(() => [
  { title: 'PID', key: 'pid', width: 80, sorter: (a, b) => a.pid - b.pid },
  { title: t('common.name'), key: 'name', render: (p) => h('div', null, [h('b', null, p.name), h('div', { class: 'muted small mono truncate', style: 'max-width:520px', title: p.cmd }, p.cmd)]) },
  { title: t('common.user'), key: 'user', width: 120, ellipsis: true },
  { title: 'CPU', key: 'cpu', width: 90, sorter: (a, b) => a.cpu - b.cpu, render: (p) => p.cpu.toFixed(1) + '%' },
  { title: 'RAM', key: 'rss', width: 110, sorter: (a, b) => a.rss - b.rss, defaultSortOrder: 'descend', render: (p) => formatBytes(p.rss) },
  {
    title: '', key: 'x', width: 60,
    render: (p) => h(NDropdown, {
      trigger: 'click', placement: 'bottom-end',
      options: [{ key: 'TERM', label: 'SIGTERM' }, { key: 'KILL', label: 'SIGKILL' }, { key: 'HUP', label: 'SIGHUP' }],
      onSelect: (k: string) => kill(p, k),
    }, () => h(NButton, { quaternary: true, size: 'small', type: 'error' }, () => h(Skull, { size: 15 }))),
  },
])
const procName = (pid: number) => procs.value.find((p) => p.pid === pid)?.name ?? ''
const portCols = computed<DataTableColumns<Port>>(() => [
  { title: t('svc.port'), key: 'port', width: 100, sorter: (a, b) => a.port - b.port, defaultSortOrder: 'ascend', render: (p) => h('b', { class: 'mono' }, p.port) },
  {
    title: t('svc.address'), key: 'addr',
    render: (p) => h('div', { class: 'row', style: 'gap:8px' }, [
      h('span', { class: 'mono' }, p.addr),
      ['0.0.0.0', '::', '*'].includes(p.addr) ? h(NTag, { size: 'tiny', type: 'warning', bordered: false }, () => t('svc.public')) : h(NTag, { size: 'tiny', bordered: false }, () => 'local'),
    ]),
  },
  { title: 'PID', key: 'pid', width: 90 },
  { title: t('svc.process'), key: 'proc', render: (p) => procName(p.pid) || '—' },
])
</script>

<template>
  <div class="page">
    <PageHeader :title="t('nav.services')" :subtitle="t('svc.subtitle')" :icon="Activity">
      <n-input v-model:value="filter" :placeholder="t('common.search')" clearable style="width: 220px">
        <template #prefix><Search :size="15" /></template>
      </n-input>
      <n-button quaternary @click="load"><RefreshCw :size="16" /></n-button>
    </PageHeader>
    <n-tabs v-model:value="tab" type="line" animated>
      <n-tab-pane name="services" :tab="t('svc.services')">
        <n-card content-style="padding: 0">
          <template #header>
            <n-radio-group v-model:value="svcFilter" size="small">
              <n-radio-button value="running">{{ t('state.running') }}</n-radio-button>
              <n-radio-button value="failed">{{ t('state.failed') }} ({{ failedCount }})</n-radio-button>
              <n-radio-button value="all">{{ t('common.all') }}</n-radio-button>
            </n-radio-group>
          </template>
          <n-data-table :columns="svcCols" :data="shownSvcs" :loading="loading" :bordered="false" :max-height="'calc(100vh - 330px)'" virtual-scroll />
        </n-card>
      </n-tab-pane>
      <n-tab-pane name="processes" :tab="t('svc.processes')">
        <n-card content-style="padding: 0">
          <n-data-table :columns="procCols" :data="shownProcs" :loading="loading" :bordered="false" :max-height="'calc(100vh - 300px)'" virtual-scroll />
        </n-card>
      </n-tab-pane>
      <n-tab-pane name="ports" :tab="t('svc.ports')">
        <n-card content-style="padding: 0">
          <n-data-table :columns="portCols" :data="ports" :loading="loading" :bordered="false" />
        </n-card>
      </n-tab-pane>
    </n-tabs>
    <n-modal v-model:show="logs.open" preset="card" :title="logs.title" style="max-width: 1000px" :bordered="false">
      <LogViewer :lines="logs.lines" height="65vh" />
    </n-modal>
  </div>
</template>
