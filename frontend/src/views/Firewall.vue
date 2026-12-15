<script setup lang="ts">
import { computed, h, onMounted, ref } from 'vue'
import { NButton, NCard, NDataTable, NModal, NForm, NFormItem, NInput, NSelect, NSwitch, NTag, NAlert, NSpin } from 'naive-ui'
import type { DataTableColumns } from 'naive-ui'
import { Shield, ShieldCheck, ShieldOff, Plus, Trash2 } from 'lucide-vue-next'
import PageHeader from '../components/PageHeader.vue'
import EmptyState from '../components/EmptyState.vue'
import { get, post, del } from '../api'
import { useUi } from '../composables/ui'
import { t } from '../i18n'

interface Rule { num: number; to: string; action: string; from: string; v6: boolean }
interface Status { installed: boolean; active: boolean; incoming: string; outgoing: string; rules: Rule[]; ssh_ports: number[] }

const { run, task, confirm } = useUi()
const st = ref<Status | null>(null)
async function load() {
  const r = await get<Status>('/firewall').catch(() => null)
  if (r) r.rules = r.rules ?? []
  st.value = r
}
onMounted(load)

async function toggle(on: boolean) {
  if (on) {
    if (!(await confirm({ title: t('fw.enableTitle'), content: t('fw.enableConfirm', { ports: (st.value?.ssh_ports ?? [22]).join(', ') }) }))) return
    await run(() => post('/firewall/enable', { extra: [80, 443] }), t('fw.enabled'))
  } else {
    if (!(await confirm({ title: t('fw.disableTitle'), content: t('fw.disableConfirm'), danger: true, ok: t('fw.disable') }))) return
    await run(() => post('/firewall/disable'), t('fw.disabled'))
  }
  load()
}

const addOpen = ref(false)
const form = ref({ action: 'allow', port: '', proto: 'tcp', from: '', note: '' })
async function add() {
  const ok = await run(() => post('/firewall/rules', form.value), t('fw.added'))
  if (ok === undefined) return
  addOpen.value = false
  load()
}
async function remove(r: Rule) {
  if (!(await confirm({ title: t('fw.deleteTitle'), content: `${r.action} ${r.to} ${r.from}`, danger: true }))) return
  await run(() => del(`/firewall/rules/${r.num}`), t('common.deleted'))
  load()
}
const presets = [
  { label: 'HTTP', port: '80' }, { label: 'HTTPS', port: '443' }, { label: 'MySQL', port: '3306' }, { label: 'PostgreSQL', port: '5432' },
  { label: 'Redis', port: '6379' }, { label: 'FTP', port: '21' }, { label: 'SMTP', port: '587' },
]

const cols = computed<DataTableColumns<Rule>>(() => [
  { title: '#', key: 'num', width: 60 },
  { title: t('fw.to'), key: 'to', render: (r) => h('div', { class: 'row', style: 'gap:8px' }, [h('b', { class: 'mono' }, r.to), r.v6 ? h(NTag, { size: 'tiny', bordered: false }, () => 'IPv6') : null]) },
  {
    title: t('fw.action'), key: 'action', width: 140,
    render: (r) => h(NTag, { size: 'small', bordered: false, type: r.action.startsWith('ALLOW') ? 'success' : r.action.startsWith('LIMIT') ? 'warning' : 'error' }, () => r.action),
  },
  { title: t('fw.from'), key: 'from', render: (r) => h('span', { class: 'mono' }, r.from === 'Anywhere' || r.from === 'Anywhere (v6)' ? t('fw.anywhere') : r.from) },
  { title: '', key: 'x', width: 60, render: (r) => h(NButton, { size: 'small', quaternary: true, type: 'error', onClick: () => remove(r) }, () => h(Trash2, { size: 15 })) },
])
</script>

<template>
  <div class="page">
    <PageHeader :title="t('nav.firewall')" :subtitle="t('fw.subtitle')" :icon="Shield">
      <n-button v-if="st?.installed" type="primary" @click="form = { action: 'allow', port: '', proto: 'tcp', from: '', note: '' }; addOpen = true">
        <Plus :size="16" style="margin-right: 6px" />{{ t('fw.addRule') }}
      </n-button>
    </PageHeader>

    <div v-if="!st" class="row" style="justify-content: center; padding: 60px"><n-spin /></div>
    <n-card v-else-if="!st.installed">
      <EmptyState :icon="Shield" :title="t('fw.installTitle')" :description="t('fw.installDesc')">
        <n-button type="primary" @click="task(() => post('/firewall/install'), t('fw.installed')).then(load)">{{ t('common.install') }} ufw</n-button>
      </EmptyState>
    </n-card>
    <template v-else>
      <n-card class="hero" :class="{ on: st.active }">
        <div class="row" style="gap: 18px">
          <div class="shield"><component :is="st.active ? ShieldCheck : ShieldOff" :size="28" /></div>
          <div class="grow">
            <h3>{{ st.active ? t('fw.activeTitle') : t('fw.inactiveTitle') }}</h3>
            <div class="muted small">
              {{ t('fw.policy') }}: <b>{{ t('fw.incoming') }} {{ st.incoming || '—' }}</b> · <b>{{ t('fw.outgoing') }} {{ st.outgoing || '—' }}</b> · SSH {{ st.ssh_ports.join(', ') }}
            </div>
          </div>
          <n-switch :value="st.active" size="large" @update:value="toggle" />
        </div>
      </n-card>
      <n-alert v-if="!st.active" type="info" :show-icon="false" style="margin: 16px 0">{{ t('fw.inactiveHint') }}</n-alert>
      <n-card :title="t('fw.rules')" content-style="padding: 0" style="margin-top: 16px">
        <n-data-table :columns="cols" :data="st.rules" :bordered="false" />
      </n-card>
    </template>

    <n-modal v-model:show="addOpen" preset="card" :title="t('fw.addRule')" style="max-width: 520px" :bordered="false">
      <n-form label-placement="top" :show-feedback="false" class="stack" style="gap: 14px">
        <div class="row" style="flex-wrap: wrap; gap: 6px">
          <n-button v-for="p in presets" :key="p.label" size="tiny" secondary @click="form.port = p.port">{{ p.label }}</n-button>
        </div>
        <div class="grid" style="grid-template-columns: 1fr 1fr 120px; gap: 12px">
          <n-form-item :label="t('fw.action')">
            <n-select v-model:value="form.action" :options="[{ label: 'Allow', value: 'allow' }, { label: 'Deny', value: 'deny' }, { label: 'Limit', value: 'limit' }]" />
          </n-form-item>
          <n-form-item :label="t('svc.port')"><n-input v-model:value="form.port" class="mono" placeholder="8080 / 3000:3010" /></n-form-item>
          <n-form-item :label="t('fw.proto')">
            <n-select v-model:value="form.proto" :options="['tcp', 'udp', 'any'].map((v) => ({ label: v, value: v }))" />
          </n-form-item>
        </div>
        <n-form-item :label="t('fw.from')"><n-input v-model:value="form.from" class="mono" :placeholder="t('fw.fromHint')" /></n-form-item>
        <n-form-item :label="t('fw.note')"><n-input v-model:value="form.note" :placeholder="t('common.optional')" /></n-form-item>
      </n-form>
      <template #footer><n-button type="primary" block :disabled="!form.port" @click="add">{{ t('fw.addRule') }}</n-button></template>
    </n-modal>
  </div>
</template>

<style scoped>
.hero {
  transition: border-color 0.2s;
}
.hero.on {
  border-color: color-mix(in srgb, #10b981 40%, var(--border)) !important;
  background: linear-gradient(120deg, color-mix(in srgb, #10b981 7%, var(--surface)), var(--surface));
}
.shield {
  width: 56px;
  height: 56px;
  border-radius: 16px;
  display: grid;
  place-items: center;
  background: color-mix(in srgb, var(--muted) 15%, transparent);
  color: var(--muted);
}
.hero.on .shield {
  background: color-mix(in srgb, #10b981 16%, transparent);
  color: #10b981;
}
h3 {
  margin: 0 0 4px;
  font-size: 17px;
}
</style>
