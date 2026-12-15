<script setup lang="ts">
import { computed, h, onMounted, ref } from 'vue'
import {
  NButton, NCard, NDataTable, NTabs, NTabPane, NModal, NForm, NFormItem, NInput, NInputNumber, NSelect, NSwitch, NDropdown,
  NDrawer, NDrawerContent, NTag, NSpin,
} from 'naive-ui'
import type { DataTableColumns } from 'naive-ui'
import { Container, Plus, Trash2, RefreshCw, MoreHorizontal, Download, Layers, Play, Square, RotateCw, ScrollText, Sparkles } from 'lucide-vue-next'
import PageHeader from '../components/PageHeader.vue'
import StatusBadge from '../components/StatusBadge.vue'
import EmptyState from '../components/EmptyState.vue'
import LogViewer from '../components/LogViewer.vue'
import CodeEditor from '../components/CodeEditor.vue'
import { get, post, put, del } from '../api'
import { useUi } from '../composables/ui'
import { t } from '../i18n'

interface Status { installed: boolean; running: boolean; version: string; compose: string }
interface Ctr { ID: string; Names: string; Image: string; State: string; Status: string; Ports: string; CreatedAt: string; cpu?: string; mem?: string; compose?: string }
interface Img { ID: string; Repository: string; Tag: string; Size: string; CreatedSince: string }
interface Proj { name: string; running: number; services: number; status: string }

const { run, task, confirm } = useUi()
const status = ref<Status | null>(null)
const tab = ref('containers')
const ctrs = ref<Ctr[]>([])
const imgs = ref<Img[]>([])
const projs = ref<Proj[]>([])
const loading = ref(false)

async function load() {
  status.value = await get<Status>('/docker').catch(() => ({ installed: false, running: false, version: '', compose: '' }))
  if (!status.value.running) return
  loading.value = true
  const [c, i, p] = await Promise.all([
    get<Ctr[]>('/docker/containers').catch(() => []),
    get<Img[]>('/docker/images').catch(() => []),
    get<Proj[]>('/docker/compose').catch(() => []),
  ])
  ctrs.value = c ?? []
  imgs.value = i ?? []
  projs.value = p ?? []
  loading.value = false
}
onMounted(load)

// --- containers ---------------------------------------------------------------------
async function act(c: Ctr, action: string) {
  if (action === 'logs') return showLogs(c)
  if (action === 'remove' && !(await confirm({ title: t('docker.removeTitle'), content: t('docker.removeConfirm', { n: c.Names }), danger: true }))) return
  await run(() => post(`/docker/containers/${c.ID}/${action}`), t('common.done'))
  load()
}
const logs = ref<{ open: boolean; title: string; lines: string[] }>({ open: false, title: '', lines: [] })
async function showLogs(c: Ctr) {
  const l = await run(() => get<string[]>(`/docker/containers/${c.ID}/logs?lines=500`))
  if (l) logs.value = { open: true, title: c.Names, lines: l }
}
const ctrCols = computed<DataTableColumns<Ctr>>(() => [
  {
    title: t('common.name'), key: 'Names',
    render: (c) => h('div', null, [
      h('div', { class: 'row', style: 'gap:8px' }, [h('b', null, c.Names), c.compose ? h(NTag, { size: 'tiny', bordered: false, type: 'info' }, () => c.compose) : null]),
      h('div', { class: 'muted small mono truncate', style: 'max-width:280px' }, c.Image),
    ]),
  },
  { title: t('common.status'), key: 'State', width: 190, render: (c) => h('div', null, [h(StatusBadge, { state: c.State }), h('div', { class: 'muted small', style: 'margin-top:3px' }, c.Status)]) },
  { title: t('docker.ports'), key: 'Ports', ellipsis: { tooltip: true }, render: (c) => h('span', { class: 'mono small' }, c.Ports || '—') },
  { title: 'CPU', key: 'cpu', width: 80, render: (c) => c.cpu || '—' },
  { title: 'RAM', key: 'mem', width: 150, ellipsis: true, render: (c) => h('span', { class: 'small' }, c.mem || '—') },
  {
    title: '', key: 'x', width: 60,
    render: (c) => h(NDropdown, {
      trigger: 'click', placement: 'bottom-end',
      options: [
        c.State === 'running' ? { key: 'stop', label: t('common.stop') } : { key: 'start', label: t('common.start') },
        { key: 'restart', label: t('common.restart') },
        c.State === 'paused' ? { key: 'unpause', label: t('docker.unpause') } : { key: 'pause', label: t('docker.pause'), disabled: c.State !== 'running' },
        { key: 'logs', label: t('common.logs') },
        { type: 'divider', key: 'd' },
        { key: 'remove', label: t('common.delete'), props: { style: 'color:#ef4444' } },
      ],
      onSelect: (k: string) => act(c, k),
    }, () => h(NButton, { quaternary: true, size: 'small' }, () => h(MoreHorizontal, { size: 16 }))),
  },
])

// --- run container ---------------------------------------------------------------------
const runOpen = ref(false)
const spec = ref({ name: '', image: '', restart: 'unless-stopped', memory_mb: 0, ports: [] as { host: number; container: number; proto: string; public: boolean }[], env: '' , volumes: [] as { host: string; container: string }[] })
function openRun(image = '') {
  spec.value = { name: '', image, restart: 'unless-stopped', memory_mb: 0, ports: [], env: '', volumes: [] }
  runOpen.value = true
}
async function runCtr() {
  const s = spec.value
  runOpen.value = false
  const ok = await task(() => post('/docker/containers', { ...s, env: s.env.split('\n').map((l) => l.trim()).filter((l) => l.includes('=')) }), t('docker.started'))
  if (!ok) runOpen.value = true
  load()
}

// --- images -------------------------------------------------------------------------------
const pullName = ref('')
async function pull() {
  if (!pullName.value) return
  await task(() => post('/docker/images/pull', { name: pullName.value }), t('docker.pulled'))
  pullName.value = ''
  load()
}
async function rmi(i: Img) {
  const ref_ = i.Repository === '<none>' ? i.ID : `${i.Repository}:${i.Tag}`
  if (!(await confirm({ title: t('docker.rmiTitle'), content: ref_, danger: true }))) return
  await run(() => post('/docker/images/remove', { name: ref_ }), t('common.deleted'))
  load()
}
const imgCols = computed<DataTableColumns<Img>>(() => [
  { title: t('docker.repository'), key: 'Repository', render: (i) => h('b', { class: 'mono' }, i.Repository) },
  { title: 'Tag', key: 'Tag', width: 160, render: (i) => h(NTag, { size: 'small', bordered: false }, () => i.Tag) },
  { title: 'ID', key: 'ID', width: 140, render: (i) => h('span', { class: 'mono muted small' }, i.ID.replace('sha256:', '').slice(0, 12)) },
  { title: t('common.size'), key: 'Size', width: 110 },
  { title: t('common.created'), key: 'CreatedSince', width: 150 },
  {
    title: '', key: 'x', width: 100,
    render: (i) => h('div', { class: 'row', style: 'gap:4px;justify-content:flex-end' }, [
      h(NButton, { size: 'small', quaternary: true, title: t('docker.run'), onClick: () => openRun(`${i.Repository}:${i.Tag}`) }, () => h(Play, { size: 15 })),
      h(NButton, { size: 'small', quaternary: true, type: 'error', onClick: () => rmi(i) }, () => h(Trash2, { size: 15 })),
    ]),
  },
])

// --- compose ------------------------------------------------------------------------------
const stack = ref<{ open: boolean; name: string; content: string; isNew: boolean }>({ open: false, name: '', content: '', isNew: true })
const sample = `services:\n  web:\n    image: nginx:alpine\n    restart: unless-stopped\n    ports:\n      - "127.0.0.1:8080:80"\n`
async function openStack(p?: Proj) {
  if (!p) return (stack.value = { open: true, name: '', content: sample, isNew: true })
  const r = await run(() => get<{ content: string }>(`/docker/compose/${p.name}`))
  if (r) stack.value = { open: true, name: p.name, content: r.content, isNew: false }
}
async function saveStack(up: boolean) {
  const s = stack.value
  const ok = await run(() => put(`/docker/compose/${s.name}`, { content: s.content }), t('common.saved'))
  if (ok === undefined) return
  s.isNew = false
  if (up) {
    s.open = false
    await task(() => post(`/docker/compose/${s.name}/up`), t('docker.stackUp'))
  }
  load()
}
async function stackAction(p: Proj, action: string) {
  if (action === 'edit') return openStack(p)
  if (action === 'logs') {
    const l = await run(() => get<string[]>(`/docker/compose/${p.name}/logs?lines=500`))
    if (l) logs.value = { open: true, title: p.name, lines: l }
    return
  }
  if (action === 'delete') {
    if (!(await confirm({ title: t('docker.stackDeleteTitle'), content: t('docker.stackDeleteConfirm', { n: p.name }), danger: true }))) return
    await task(() => del(`/docker/compose/${p.name}`))
  } else await task(() => post(`/docker/compose/${p.name}/${action}`))
  load()
}

async function prune() {
  if (!(await confirm({ title: t('docker.pruneTitle'), content: t('docker.pruneConfirm') }))) return
  await task(() => post('/docker/prune'), t('docker.pruned'))
  load()
}
</script>

<template>
  <div class="page">
    <PageHeader :title="'Docker'" :subtitle="t('docker.subtitle')" :icon="Container">
      <template #meta>
        <div v-if="status?.installed" class="row small" style="margin-top: 6px; gap: 10px">
          <StatusBadge :state="status.running ? 'running' : 'stopped'" />
          <span class="muted">Engine {{ status.version }}</span>
          <span v-if="status.compose" class="muted">· Compose {{ status.compose }}</span>
        </div>
      </template>
      <template v-if="status?.running">
        <n-button quaternary @click="load"><RefreshCw :size="16" /></n-button>
        <n-button @click="prune"><Sparkles :size="15" style="margin-right: 6px" />{{ t('docker.prune') }}</n-button>
      </template>
    </PageHeader>

    <div v-if="!status" class="row" style="justify-content: center; padding: 60px"><n-spin /></div>
    <n-card v-else-if="!status.installed">
      <EmptyState :icon="Container" :title="t('docker.installTitle')" :description="t('docker.installDesc')">
        <n-button type="primary" @click="task(() => post('/docker/install'), t('docker.installed')).then(load)">{{ t('docker.install') }}</n-button>
      </EmptyState>
    </n-card>
    <n-card v-else-if="!status.running">
      <EmptyState :icon="Container" :title="t('docker.stoppedTitle')" :description="t('docker.stoppedDesc')">
        <n-button type="primary" @click="run(() => post('/services/docker/start')).then(load)">{{ t('common.start') }}</n-button>
      </EmptyState>
    </n-card>

    <n-tabs v-else v-model:value="tab" type="line" animated>
      <n-tab-pane name="containers" :tab="`${t('docker.containers')} (${ctrs.length})`">
        <n-card content-style="padding: 0">
          <template #header>
            <div class="row-between" style="padding: 2px 0">
              <span class="muted small">{{ t('docker.runningOf', { n: ctrs.filter((c) => c.State === 'running').length, total: ctrs.length }) }}</span>
              <n-button type="primary" size="small" @click="openRun()"><Plus :size="15" style="margin-right: 4px" />{{ t('docker.runContainer') }}</n-button>
            </div>
          </template>
          <n-data-table :columns="ctrCols" :data="ctrs" :loading="loading" :bordered="false" />
        </n-card>
      </n-tab-pane>
      <n-tab-pane name="compose" :tab="`${t('docker.stacks')} (${projs.length})`">
        <div class="row-between" style="margin-bottom: 14px">
          <span class="muted small">{{ t('docker.stacksHint') }}</span>
          <n-button type="primary" size="small" @click="openStack()"><Plus :size="15" style="margin-right: 4px" />{{ t('docker.newStack') }}</n-button>
        </div>
        <n-card v-if="!projs.length"><EmptyState :icon="Layers" :title="t('docker.noStacks')" :description="t('docker.noStacksDesc')" /></n-card>
        <div class="cards">
          <n-card v-for="p in projs" :key="p.name" class="hover-card" @click="openStack(p)">
            <div class="row-between">
              <div class="row"><div class="icon-tile"><Layers :size="18" /></div><div><b>{{ p.name }}</b><div class="muted small">{{ t('docker.services', { r: p.running, n: p.services }) }}</div></div></div>
              <StatusBadge :state="p.running === 0 ? 'stopped' : p.running < p.services ? 'partial' : 'running'" />
            </div>
            <div class="row" style="margin-top: 14px; gap: 6px" @click.stop>
              <n-button size="small" secondary @click="stackAction(p, 'up')"><Play :size="14" /></n-button>
              <n-button size="small" secondary @click="stackAction(p, 'restart')"><RotateCw :size="14" /></n-button>
              <n-button size="small" secondary @click="stackAction(p, 'down')"><Square :size="13" /></n-button>
              <n-button size="small" secondary @click="stackAction(p, 'pull')"><Download :size="14" /></n-button>
              <n-button size="small" secondary @click="stackAction(p, 'logs')"><ScrollText :size="14" /></n-button>
              <div class="grow" />
              <n-button size="small" quaternary type="error" @click="stackAction(p, 'delete')"><Trash2 :size="14" /></n-button>
            </div>
          </n-card>
        </div>
      </n-tab-pane>
      <n-tab-pane name="images" :tab="`${t('docker.images')} (${imgs.length})`">
        <n-card content-style="padding: 0">
          <template #header>
            <div class="row" style="max-width: 460px">
              <n-input v-model:value="pullName" placeholder="nginx:alpine" class="mono" size="small" @keyup.enter="pull" />
              <n-button size="small" type="primary" @click="pull"><Download :size="14" style="margin-right: 4px" />{{ t('docker.pull') }}</n-button>
            </div>
          </template>
          <n-data-table :columns="imgCols" :data="imgs" :loading="loading" :bordered="false" />
        </n-card>
      </n-tab-pane>
    </n-tabs>

    <n-modal v-model:show="runOpen" preset="card" :title="t('docker.runContainer')" style="max-width: 600px" :bordered="false">
      <n-form label-placement="top" :show-feedback="false" class="stack" style="gap: 14px">
        <div class="grid grid-2" style="gap: 12px">
          <n-form-item :label="t('common.name')"><n-input v-model:value="spec.name" class="mono" placeholder="web" /></n-form-item>
          <n-form-item :label="t('docker.image')"><n-input v-model:value="spec.image" class="mono" placeholder="nginx:alpine" /></n-form-item>
        </div>
        <n-form-item :label="t('docker.ports')">
          <div class="stack" style="gap: 8px; width: 100%">
            <div v-for="(p, i) in spec.ports" :key="i" class="row">
              <n-input-number v-model:value="p.host" :placeholder="t('docker.hostPort')" :show-button="false" />
              <span class="muted">→</span>
              <n-input-number v-model:value="p.container" :placeholder="t('docker.containerPort')" :show-button="false" />
              <n-select v-model:value="p.proto" :options="[{ label: 'tcp', value: 'tcp' }, { label: 'udp', value: 'udp' }]" style="width: 90px" />
              <n-switch v-model:value="p.public" size="small"><template #checked>{{ t('docker.public') }}</template><template #unchecked>local</template></n-switch>
              <n-button quaternary size="small" @click="spec.ports.splice(i, 1)"><Trash2 :size="14" /></n-button>
            </div>
            <n-button dashed size="small" @click="spec.ports.push({ host: 8080, container: 80, proto: 'tcp', public: false })">+ {{ t('docker.addPort') }}</n-button>
          </div>
        </n-form-item>
        <n-form-item :label="t('docker.volumes')">
          <div class="stack" style="gap: 8px; width: 100%">
            <div v-for="(v, i) in spec.volumes" :key="i" class="row">
              <n-input v-model:value="v.host" placeholder="/srv/data/web" class="mono" />
              <span class="muted">→</span>
              <n-input v-model:value="v.container" placeholder="/data" class="mono" />
              <n-button quaternary size="small" @click="spec.volumes.splice(i, 1)"><Trash2 :size="14" /></n-button>
            </div>
            <n-button dashed size="small" @click="spec.volumes.push({ host: '', container: '' })">+ {{ t('docker.addVolume') }}</n-button>
          </div>
        </n-form-item>
        <n-form-item :label="t('apps.env')"><n-input v-model:value="spec.env" type="textarea" class="mono" placeholder="KEY=value" :autosize="{ minRows: 2, maxRows: 6 }" /></n-form-item>
        <div class="grid grid-2" style="gap: 12px">
          <n-form-item :label="t('docker.restart')">
            <n-select v-model:value="spec.restart" :options="['unless-stopped', 'always', 'on-failure', 'no'].map((v) => ({ label: v, value: v }))" />
          </n-form-item>
          <n-form-item :label="t('apps.memory')"><n-input-number v-model:value="spec.memory_mb" :min="0" :step="128"><template #suffix>MB</template></n-input-number></n-form-item>
        </div>
      </n-form>
      <template #footer><n-button type="primary" block :disabled="!spec.name || !spec.image" @click="runCtr">{{ t('docker.run') }}</n-button></template>
    </n-modal>

    <n-drawer v-model:show="stack.open" :width="760">
      <n-drawer-content :title="stack.isNew ? t('docker.newStack') : stack.name" closable :native-scrollbar="false" body-content-style="display:flex;flex-direction:column;gap:12px;height:100%">
        <n-input v-if="stack.isNew" v-model:value="stack.name" :placeholder="t('docker.stackName')" class="mono" />
        <div class="muted small mono">/srv/compose/{{ stack.name || '…' }}/compose.yaml</div>
        <CodeEditor v-model="stack.content" filename="compose.yaml" height="calc(100vh - 260px)" @save="saveStack(false)" />
        <template #footer>
          <div class="row">
            <n-button :disabled="!stack.name" @click="saveStack(false)">{{ t('common.save') }}</n-button>
            <n-button type="primary" :disabled="!stack.name" @click="saveStack(true)">{{ t('docker.saveUp') }}</n-button>
          </div>
        </template>
      </n-drawer-content>
    </n-drawer>

    <n-modal v-model:show="logs.open" preset="card" :title="logs.title" style="max-width: 1000px" :bordered="false">
      <LogViewer :lines="logs.lines" height="65vh" />
    </n-modal>
  </div>
</template>
