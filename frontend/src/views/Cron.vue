<script setup lang="ts">
import { computed, h, onMounted, ref } from 'vue'
import { NButton, NCard, NDataTable, NDrawer, NDrawerContent, NForm, NFormItem, NInput, NSwitch, NModal, NTag } from 'naive-ui'
import type { DataTableColumns } from 'naive-ui'
import { Clock, Plus, Play, Pencil, Trash2, ScrollText } from 'lucide-vue-next'
import PageHeader from '../components/PageHeader.vue'
import EmptyState from '../components/EmptyState.vue'
import LogViewer from '../components/LogViewer.vue'
import { get, post, put, del } from '../api'
import { useUi } from '../composables/ui'
import { t } from '../i18n'

interface Job { id: number; name: string; schedule: string; user: string; command: string; enabled: boolean }

const { run, task, confirm } = useUi()
const jobs = ref<Job[] | null>(null)
async function load() {
  jobs.value = await get<Job[]>('/cron').catch(() => [])
}
onMounted(load)

const presets = computed(() => [
  { label: t('cron.p.minute'), value: '* * * * *' },
  { label: t('cron.p.5min'), value: '*/5 * * * *' },
  { label: t('cron.p.hourly'), value: '0 * * * *' },
  { label: t('cron.p.daily'), value: '0 3 * * *' },
  { label: t('cron.p.weekly'), value: '0 3 * * 0' },
  { label: t('cron.p.monthly'), value: '0 3 1 * *' },
  { label: t('cron.p.reboot'), value: '@reboot' },
])

/** Human-readable summary of common cron expressions. */
function describe(s: string): string {
  const p = presets.value.find((x) => x.value === s)
  if (p) return p.label
  const m = s.match(/^(\d+) (\d+) \* \* \*$/)
  if (m) return t('cron.dailyAt', { time: `${m[2]!.padStart(2, '0')}:${m[1]!.padStart(2, '0')}` })
  const e = s.match(/^\*\/(\d+) \* \* \* \*$/)
  if (e) return t('cron.everyN', { n: e[1]! })
  return s
}

const drawer = ref(false)
const form = ref<Job>({ id: 0, name: '', schedule: '0 3 * * *', user: 'root', command: '', enabled: true })
function openEdit(j?: Job) {
  form.value = j ? { ...j } : { id: 0, name: '', schedule: '0 3 * * *', user: 'root', command: '', enabled: true }
  drawer.value = true
}
async function save() {
  const f = form.value
  const ok = await run(() => (f.id ? put(`/cron/${f.id}`, f) : post('/cron', f)), t('common.saved'))
  if (ok === undefined) return
  drawer.value = false
  load()
}
async function toggle(j: Job, enabled: boolean) {
  await run(() => put(`/cron/${j.id}`, { ...j, enabled }))
  load()
}
async function remove(j: Job) {
  if (!(await confirm({ title: t('cron.deleteTitle'), content: j.name, danger: true }))) return
  await run(() => del(`/cron/${j.id}`), t('common.deleted'))
  load()
}
const logs = ref<{ open: boolean; title: string; lines: string[] }>({ open: false, title: '', lines: [] })
async function showLog(j: Job) {
  const r = await run(() => get<{ log: string }>(`/cron/${j.id}/log`))
  if (r) logs.value = { open: true, title: j.name, lines: r.log ? r.log.split('\n') : [t('cron.noLog')] }
}

const cols = computed<DataTableColumns<Job>>(() => [
  { title: '', key: 'enabled', width: 70, render: (j) => h(NSwitch, { value: j.enabled, size: 'small', 'onUpdate:value': (v: boolean) => toggle(j, v) }) },
  { title: t('common.name'), key: 'name', render: (j) => h('div', null, [h('b', null, j.name), h('div', { class: 'muted small mono truncate', style: 'max-width:520px' }, j.command)]) },
  { title: t('cron.schedule'), key: 'schedule', width: 220, render: (j) => h('div', null, [h('div', null, describe(j.schedule)), h('div', { class: 'muted small mono' }, j.schedule)]) },
  { title: t('common.user'), key: 'user', width: 100, render: (j) => h(NTag, { size: 'small', bordered: false }, () => j.user) },
  {
    title: '', key: 'x', width: 170,
    render: (j) => h('div', { class: 'row', style: 'gap:2px;justify-content:flex-end' }, [
      h(NButton, { size: 'small', quaternary: true, title: t('cron.runNow'), onClick: () => task(() => post(`/cron/${j.id}/run`)) }, () => h(Play, { size: 15 })),
      h(NButton, { size: 'small', quaternary: true, title: t('common.logs'), onClick: () => showLog(j) }, () => h(ScrollText, { size: 15 })),
      h(NButton, { size: 'small', quaternary: true, onClick: () => openEdit(j) }, () => h(Pencil, { size: 15 })),
      h(NButton, { size: 'small', quaternary: true, type: 'error', onClick: () => remove(j) }, () => h(Trash2, { size: 15 })),
    ]),
  },
])
</script>

<template>
  <div class="page">
    <PageHeader :title="t('nav.cron')" :subtitle="t('cron.subtitle')" :icon="Clock">
      <n-button type="primary" @click="openEdit()"><Plus :size="16" style="margin-right: 6px" />{{ t('cron.new') }}</n-button>
    </PageHeader>
    <n-card v-if="jobs && !jobs.length">
      <EmptyState :icon="Clock" :title="t('cron.emptyTitle')" :description="t('cron.emptyDesc')">
        <n-button type="primary" @click="openEdit()"><Plus :size="16" style="margin-right: 6px" />{{ t('cron.new') }}</n-button>
      </EmptyState>
    </n-card>
    <n-card v-else content-style="padding: 0">
      <n-data-table :columns="cols" :data="jobs ?? []" :loading="!jobs" :bordered="false" />
    </n-card>

    <n-drawer v-model:show="drawer" :width="520">
      <n-drawer-content :title="form.id ? form.name : t('cron.new')" closable>
        <n-form label-placement="top" :show-feedback="false" class="stack" style="gap: 16px">
          <n-form-item :label="t('common.name')"><n-input v-model:value="form.name" :placeholder="t('cron.namePh')" /></n-form-item>
          <n-form-item :label="t('cron.schedule')">
            <div class="stack" style="gap: 8px; width: 100%">
              <div class="row" style="flex-wrap: wrap; gap: 6px">
                <n-button v-for="p in presets" :key="p.value" size="tiny" :type="form.schedule === p.value ? 'primary' : 'default'" :secondary="form.schedule !== p.value" @click="form.schedule = p.value">{{ p.label }}</n-button>
              </div>
              <n-input v-model:value="form.schedule" class="mono" placeholder="m h dom mon dow" />
              <div class="muted small">{{ describe(form.schedule) }} · <span class="mono">{{ t('cron.fields') }}</span></div>
            </div>
          </n-form-item>
          <n-form-item :label="t('cron.command')">
            <n-input v-model:value="form.command" type="textarea" class="mono" :autosize="{ minRows: 3, maxRows: 10 }" placeholder="cd /srv/apps/my-app/current && ./cleanup.sh" />
          </n-form-item>
          <n-form-item :label="t('cron.runAs')"><n-input v-model:value="form.user" class="mono" /></n-form-item>
          <div class="row-between"><b>{{ t('cron.enabled') }}</b><n-switch v-model:value="form.enabled" /></div>
        </n-form>
        <template #footer>
          <div class="row">
            <n-button @click="drawer = false">{{ t('common.cancel') }}</n-button>
            <n-button type="primary" :disabled="!form.name || !form.command" @click="save">{{ t('common.save') }}</n-button>
          </div>
        </template>
      </n-drawer-content>
    </n-drawer>

    <n-modal v-model:show="logs.open" preset="card" :title="logs.title" style="max-width: 1000px" :bordered="false">
      <LogViewer :lines="logs.lines" height="60vh" />
    </n-modal>
  </div>
</template>
