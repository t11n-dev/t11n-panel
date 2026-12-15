<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { NButton, NCard, NSelect, NTag, NSpin, NAlert, NSkeleton } from 'naive-ui'
import { Cpu, Download, Trash2, Check } from 'lucide-vue-next'
import PageHeader from '../components/PageHeader.vue'
import RuntimeBadge from '../components/RuntimeBadge.vue'
import CopyField from '../components/CopyField.vue'
import { get, post } from '../api'
import type { RtVersion } from '../types'
import { useUi } from '../composables/ui'
import { t } from '../i18n'

interface Provider { name: string; title: string; backend: string; available: boolean; setup: boolean; hint?: string }

const { task, confirm } = useUi()
const providers = ref<Provider[] | null>(null)
const installedAll = ref<Record<string, RtVersion[]>>({})
const current = ref('')
const remote = ref<string[]>([])
const loadingRemote = ref(false)
const pick = ref<string | null>(null)

async function load() {
  const [p, i] = await Promise.all([get<Provider[]>('/runtimes').catch(() => []), get<Record<string, RtVersion[]>>('/runtimes/installed').catch(() => ({}))])
  providers.value = p
  installedAll.value = i ?? {}
  if (!current.value && p.length) select(p[0]!.name)
}
onMounted(load)

const cur = computed(() => providers.value?.find((p) => p.name === current.value))
const installed = computed(() => installedAll.value[current.value] ?? [])

async function select(name: string) {
  current.value = name
  remote.value = []
  pick.value = null
  if (!providers.value?.find((p) => p.name === name)?.available) return
  loadingRemote.value = true
  remote.value = (await get<string[] | null>(`/runtimes/${name}/remote`).catch(() => [])) ?? []
  loadingRemote.value = false
  pick.value = remote.value.find((v) => !installed.value.some((i) => i.version.startsWith(v))) ?? remote.value[0] ?? null
}
async function setup() {
  const name = current.value
  if (await task(() => post(`/runtimes/${name}/setup`), t('rt.ready'))) {
    await load()
    select(name)
  }
}
async function install() {
  if (!pick.value) return
  await task(() => post(`/runtimes/${current.value}/install`, { version: pick.value }), t('rt.installed', { v: `${cur.value?.title} ${pick.value}` }))
  load()
}
async function uninstall(v: RtVersion) {
  if (!(await confirm({ title: t('rt.uninstallTitle'), content: t('rt.uninstallConfirm', { v: `${cur.value?.title} ${v.version}` }), danger: true, ok: t('rt.uninstall') }))) return
  await task(() => post(`/runtimes/${current.value}/uninstall`, { version: v.version }), t('rt.removed'))
  load()
}
</script>

<template>
  <div class="page">
    <PageHeader :title="t('nav.runtimes')" :subtitle="t('rt.subtitle')" :icon="Cpu" />

    <div class="rt-layout">
      <div class="rt-list">
        <template v-if="!providers"><n-skeleton v-for="i in 6" :key="i" height="58px" style="border-radius: 12px" /></template>
        <div v-for="p in providers ?? []" :key="p.name" class="rt-item" :class="{ on: current === p.name }" @click="select(p.name)">
          <RuntimeBadge :name="p.name" :size="36" />
          <div class="grow">
            <b>{{ p.title }}</b>
            <div class="muted small">{{ p.backend }}</div>
          </div>
          <n-tag v-if="installedAll[p.name]?.length" size="small" round :bordered="false" type="success">{{ installedAll[p.name]!.length }}</n-tag>
        </div>
      </div>

      <div v-if="cur" class="stack" style="gap: 16px">
        <n-card>
          <div class="row" style="gap: 16px">
            <RuntimeBadge :name="cur.name" :size="54" />
            <div class="grow">
              <h2 style="margin: 0; font-size: 20px">{{ cur.title }}</h2>
              <div class="muted small">{{ t('rt.managedBy', { b: cur.backend }) }} · <span class="mono">/opt/t11n/runtimes</span></div>
            </div>
          </div>
          <div v-if="!cur.available && cur.setup" class="install-row" style="align-items: center">
            <div class="grow muted small">{{ t('rt.setupHint', { n: cur.title }) }}</div>
            <n-button type="primary" @click="setup"><Download :size="15" style="margin-right: 6px" />{{ t('rt.setup', { n: cur.title }) }}</n-button>
          </div>
          <n-alert v-else-if="!cur.available" type="warning" :show-icon="false" style="margin-top: 16px">{{ cur.hint || t('rt.unavailable') }}</n-alert>
          <div v-else class="install-row">
            <n-select v-model:value="pick" :options="remote.map((v) => ({ label: v, value: v }))" :loading="loadingRemote" filterable :placeholder="t('rt.chooseVersion')" style="max-width: 260px" />
            <n-button type="primary" :disabled="!pick" @click="install"><Download :size="15" style="margin-right: 6px" />{{ t('common.install') }}</n-button>
          </div>
        </n-card>

        <n-card :title="t('rt.installedVersions')">
          <div v-if="!installed.length" class="muted small">{{ t('rt.none') }}</div>
          <div v-for="v in installed" :key="v.version" class="ver">
            <div class="ver-badge"><Check :size="14" /></div>
            <div class="grow" style="min-width: 0">
              <b class="mono">{{ v.version }}</b>
              <div class="muted small mono truncate">{{ v.path }}</div>
            </div>
            <n-button size="small" quaternary type="error" @click="uninstall(v)"><Trash2 :size="15" /></n-button>
          </div>
          <div v-if="installed.length" style="margin-top: 16px">
            <div class="label" style="margin-bottom: 6px">{{ t('rt.useInShell') }}</div>
            <CopyField :value="`export PATH=${installed[0]!.path}:$PATH`" />
          </div>
        </n-card>
      </div>
      <n-spin v-else-if="!providers" />
    </div>
  </div>
</template>

<style scoped>
.rt-layout {
  display: grid;
  grid-template-columns: 280px minmax(0, 1fr);
  gap: 18px;
  align-items: start;
}
.rt-list {
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.rt-item {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 10px 12px;
  border-radius: 12px;
  border: 1px solid transparent;
  cursor: pointer;
  transition: background 0.15s;
}
.rt-item:hover {
  background: var(--surface-2);
}
.rt-item.on {
  background: var(--surface);
  border-color: var(--border);
  box-shadow: 0 6px 20px -12px var(--glow);
}
.install-row {
  display: flex;
  gap: 10px;
  margin-top: 18px;
  padding-top: 18px;
  border-top: 1px solid var(--border);
}
.ver {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 10px 0;
  border-bottom: 1px solid var(--border);
}
.ver:last-of-type {
  border-bottom: none;
}
.ver-badge {
  width: 26px;
  height: 26px;
  border-radius: 8px;
  display: grid;
  place-items: center;
  background: color-mix(in srgb, #10b981 15%, transparent);
  color: #10b981;
}
@media (max-width: 900px) {
  .rt-layout {
    grid-template-columns: 1fr;
  }
}
</style>
