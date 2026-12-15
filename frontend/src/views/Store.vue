<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { NButton, NCard, NModal, NForm, NFormItem, NInput, NCheckbox, NSkeleton, NTabs, NTab } from 'naive-ui'
import { Store, Trash2, ArrowRight, Zap, CircleCheck, Circle } from 'lucide-vue-next'
import PageHeader from '../components/PageHeader.vue'
import StatusBadge from '../components/StatusBadge.vue'
import RuntimeBadge from '../components/RuntimeBadge.vue'
import { get, post } from '../api'
import type { RtVersion } from '../types'
import { useUi } from '../composables/ui'
import { t } from '../i18n'

interface Item {
  id: string; title: string; category: string; installed: boolean; running: boolean; version?: string; service?: string
  conflicts?: string[]; page?: string; removable: boolean
}

const router = useRouter()
const { task, message } = useUi()
const items = ref<Item[] | null>(null)
const runtimes = ref<Record<string, RtVersion[]>>({})
const cat = ref('all')
const cats = ['all', 'web', 'database', 'mail', 'tools', 'security']

async function load() {
  const [l, r] = await Promise.all([
    get<Item[]>('/software').catch(() => []),
    get<Record<string, RtVersion[]>>('/runtimes/installed').catch(() => ({}) as Record<string, RtVersion[]>),
  ])
  items.value = l
  runtimes.value = r
}
onMounted(load)

const byId = (id: string) => items.value?.find((x) => x.id === id)
const shown = computed(() => (items.value ?? []).filter((x) => cat.value === 'all' || x.category === cat.value))
const webInstalled = computed(() => !!byId('nginx')?.installed || !!byId('apache')?.installed)

/** Why an item cannot be installed right now ("" = it can). */
function blocked(x: Item): string {
  const c = x.conflicts?.map(byId).find((o) => o?.installed)
  if (c) return t('store.conflict', { n: c.title })
  if (x.id === 'phpmyadmin' && !webInstalled.value) return t('store.needs')
  return ''
}

// --- install ---------------------------------------------------------------
const mailOpen = ref(false)
const mailHost = ref('')
async function install(x: Item) {
  if (x.id === 'mail') {
    mailOpen.value = true
    return
  }
  await task(() => post(`/software/${x.id}/install`), t('store.installed', { n: x.title }))
  load()
}
async function installMail() {
  mailOpen.value = false
  const ok = await task(() => post('/software/mail/install', { hostname: mailHost.value.trim() }), t('store.installed', { n: 'Mail' }))
  if (ok) router.push('/mail')
  else load()
}

// --- stacks ------------------------------------------------------------------
interface Stack { id: string; title: string; software: string[]; runtime?: string }
const stacks: Stack[] = [
  { id: 'lemp', title: 'LEMP', software: ['nginx', 'mariadb'], runtime: 'php' },
  { id: 'lamp', title: 'LAMP', software: ['apache', 'mariadb'], runtime: 'php' },
  { id: 'node', title: 'Node.js', software: ['nginx', 'postgresql'], runtime: 'node' },
  { id: 'docker', title: 'Docker', software: ['nginx', 'docker'] },
]
const stackDone = (s: Stack) => s.software.every((i) => byId(i)?.installed) && (!s.runtime || !!runtimes.value[s.runtime]?.length)
const stackBlocked = (s: Stack) => s.software.map(byId).filter((x) => x && !x.installed).map((x) => blocked(x!)).find(Boolean) ?? ''

/** A version most people want: current PHP, or the newest even (LTS) Node major. */
function pickVersion(runtime: string, versions: string[]): string | undefined {
  if (runtime === 'php') return ['8.4', '8.3'].find((v) => versions.includes(v)) ?? versions[0]
  return versions.find((v) => Number(v.split('.')[0]) % 2 === 0) ?? versions[0]
}
async function installStack(s: Stack) {
  for (const id of s.software) {
    if (byId(id)?.installed) continue
    if (!(await task(() => post(`/software/${id}/install`)))) return load()
  }
  if (s.runtime && !runtimes.value[s.runtime]?.length) {
    if (!(await task(() => post(`/runtimes/${s.runtime}/setup`)))) return load()
    const v = pickVersion(s.runtime, await get<string[]>(`/runtimes/${s.runtime}/remote`).catch(() => []))
    if (!v || !(await task(() => post(`/runtimes/${s.runtime}/install`, { version: v })))) return load()
  }
  message.success(t('store.stackDone', { n: s.title }))
  load()
}

// What each stack contains, with live state.
interface Part { key: string; id: string; title: string; version?: string; installed: boolean; runtime?: string }
const runtimeTitle: Record<string, string> = { php: 'PHP', node: 'Node.js' }
function parts(s: Stack): Part[] {
  const l: Part[] = s.software.map((id) => {
    const x = byId(id)
    return { key: id, id, title: x?.title ?? id, version: x?.version, installed: !!x?.installed }
  })
  if (s.runtime) {
    const title = runtimeTitle[s.runtime] ?? s.runtime
    const have = runtimes.value[s.runtime] ?? []
    if (!have.length) l.push({ key: s.runtime, id: s.runtime, title, installed: false, runtime: s.runtime })
    for (const v of have) l.push({ key: `${s.runtime}@${v.version}`, id: s.runtime, title, version: v.version, installed: true, runtime: s.runtime })
  }
  return l
}
const stackConflict = (s: Stack) =>
  s.software.map(byId).filter((x) => x && !x.installed).flatMap((x) => x!.conflicts ?? []).map(byId).find((x) => x?.installed)

// --- remove a stack ------------------------------------------------------------
const removingStack = ref<Stack | null>(null)
const picked = ref<string[]>([])
const stackPurge = ref(false)
const stackParts = computed(() => (removingStack.value ? parts(removingStack.value).filter((x) => x.installed) : []))
// phpMyAdmin cannot work without MariaDB and PHP, so it goes with them.
const alsoPma = computed(() => !!byId('phpmyadmin')?.installed && stackParts.value.some((x) => picked.value.includes(x.key) && (x.id === 'mariadb' || x.id === 'php')))
const pickedIds = computed(() => stackParts.value.filter((x) => picked.value.includes(x.key)).map((x) => x.id))
function openStackRemove(s: Stack) {
  removingStack.value = s
  stackPurge.value = false
  picked.value = parts(s).filter((x) => x.installed).map((x) => x.key)
}
function toggle(key: string, on: boolean) {
  picked.value = on ? [...picked.value, key] : picked.value.filter((k) => k !== key)
}
async function removeStack() {
  const title = removingStack.value!.title
  const list = stackParts.value.filter((x) => picked.value.includes(x.key)).reverse()
  const wipe = stackPurge.value
  const pma = alsoPma.value
  removingStack.value = null
  if (pma && !(await task(() => post('/software/phpmyadmin/uninstall', {})))) return load()
  for (const x of list) {
    const ok = await task(() =>
      x.runtime
        ? post(`/runtimes/${x.runtime}/uninstall`, { version: x.version })
        : post(`/software/${x.id}/uninstall`, { purge: wipe && ['mariadb', 'postgresql'].includes(x.id) }),
    )
    if (!ok) return load()
  }
  message.success(t('store.removed', { n: title }))
  load()
}

// --- remove ------------------------------------------------------------------
const removing = ref<Item | null>(null)
const purge = ref(false)
const removeText = computed(() => {
  const x = removing.value
  if (!x) return ''
  if (x.category === 'web') return t('store.removeWeb')
  if (x.id === 'docker') return t('store.removeDocker')
  if (x.id === 'mail') return t('store.removeMail')
  if (x.id === 'ftp') return t('store.removeFtp')
  if (isEngine(x)) return t('store.removeDb')
  return t('store.removeConfirm', { n: x.title })
})
const isEngine = (x: Item) => ['mariadb', 'postgresql', 'redis'].includes(x.id)
async function remove() {
  const x = removing.value!
  removing.value = null
  await task(() => post(`/software/${x.id}/uninstall`, { purge: isEngine(x) && purge.value }), t('store.removed', { n: x.title }))
  load()
}
</script>

<template>
  <div class="page">
    <PageHeader :title="t('nav.store')" :subtitle="t('store.subtitle')" :icon="Store" />

    <div class="row" style="margin-bottom: 12px"><Zap :size="17" /><b>{{ t('store.quick') }}</b><span class="muted small">{{ t('store.quickHint') }}</span></div>
    <div class="grid grid-4" style="margin-bottom: 28px">
      <n-card v-for="s in stacks" :key="s.id" size="small">
        <div class="stack">
          <b style="font-size: 16px">{{ s.title }}</b>
          <div class="muted small" style="margin: 4px 0 12px">{{ t('store.stack.' + s.id) }}</div>
          <div class="muted small" style="margin-bottom: 4px">{{ t('store.includes') }}</div>
          <div v-for="x in parts(s)" :key="x.key" class="part">
            <RuntimeBadge :name="x.id" :size="26" />
            <div class="grow" style="min-width: 0">
              <div class="truncate">{{ x.title }} <span class="muted small mono">{{ x.version }}</span></div>
              <div class="muted small">{{ t('store.part.' + x.id) }}</div>
            </div>
            <CircleCheck v-if="x.installed" :size="16" color="#10b981" :aria-label="t('store.ready')" />
            <Circle v-else :size="16" class="muted" :aria-label="t('store.notInstalled')" />
          </div>
          <div class="actions">
            <div v-if="items && stackBlocked(s)" class="muted small">{{ stackBlocked(s) }}</div>
            <n-button v-if="items && stackConflict(s)" secondary block @click="purge = false; removing = stackConflict(s)!">{{ t('store.removeTitle', { n: stackConflict(s)!.title }) }}</n-button>
            <n-button v-else-if="!items || !stackDone(s)" type="primary" secondary block :disabled="!items" @click="installStack(s)">{{ parts(s).some((x) => x.installed) ? t('store.setupRest') : t('store.setup') }}</n-button>
            <n-button v-if="items && stackDone(s)" type="error" secondary block @click="openStackRemove(s)"><Trash2 :size="15" style="margin-right: 6px" />{{ t('store.uninstall') }}</n-button>
          </div>
        </div>
      </n-card>
    </div>

    <n-tabs v-model:value="cat" type="segment" style="margin-bottom: 16px">
      <n-tab v-for="c in cats" :key="c" :name="c">{{ t('store.cat.' + c) }}</n-tab>
    </n-tabs>
    <div class="cards">
      <template v-if="!items"><n-card v-for="i in 6" :key="i"><n-skeleton text :repeat="3" /></n-card></template>
      <n-card v-for="x in shown" :key="x.id" class="item">
        <div class="row" style="align-items: flex-start; gap: 14px">
          <RuntimeBadge :name="x.id" :size="46" />
          <div class="grow">
            <div class="row-between"><b style="font-size: 15px">{{ x.title }}</b><StatusBadge v-if="x.installed && (x.service || x.running)" :state="x.running ? 'running' : 'stopped'" /></div>
            <div class="muted small" style="margin-top: 4px; min-height: 36px">{{ t('store.desc.' + x.id) }}</div>
          </div>
        </div>
        <div class="foot">
          <template v-if="x.installed">
            <span class="muted small mono grow truncate">{{ x.version }}</span>
            <n-button v-if="x.removable" size="small" secondary type="error" @click="purge = false; removing = x"><Trash2 :size="14" style="margin-right: 4px" />{{ t('store.uninstall') }}</n-button>
            <n-button v-if="x.page" size="small" secondary @click="router.push(x.page)">{{ t('store.open') }}<ArrowRight :size="14" style="margin-left: 4px" /></n-button>
          </template>
          <template v-else>
            <span class="muted small grow">{{ blocked(x) }}</span>
            <n-button size="small" type="primary" :disabled="!!blocked(x)" @click="install(x)">{{ t('common.install') }}</n-button>
          </template>
        </div>
      </n-card>
    </div>

    <n-modal v-model:show="mailOpen" preset="card" :title="t('store.mailTitle')" style="max-width: 460px" :bordered="false">
      <n-form label-placement="top" @submit.prevent="installMail">
        <n-form-item :label="t('store.mailHost')" :feedback="t('store.mailHostHint')"><n-input v-model:value="mailHost" class="mono" placeholder="mail.example.com" /></n-form-item>
        <n-button type="primary" block attr-type="submit" :disabled="!mailHost.includes('.')" style="margin-top: 14px">{{ t('common.install') }}</n-button>
      </n-form>
    </n-modal>

    <n-modal :show="!!removing" preset="card" :title="t('store.removeTitle', { n: removing?.title ?? '' })" style="max-width: 460px" :bordered="false" @update:show="(v: boolean) => !v && (removing = null)">
      <p style="margin-top: 0">{{ removeText }}</p>
      <n-checkbox v-if="removing && isEngine(removing)" v-model:checked="purge">{{ t('store.purgeData') }}</n-checkbox>
      <template #footer><n-button type="error" block @click="remove">{{ t('store.remove') }}</n-button></template>
    </n-modal>

    <n-modal :show="!!removingStack" preset="card" :title="t('store.removeTitle', { n: removingStack?.title ?? '' })" style="max-width: 480px" :bordered="false" @update:show="(v: boolean) => !v && (removingStack = null)">
      <p style="margin-top: 0">{{ t('store.removeStack') }}</p>
      <div v-for="x in stackParts" :key="x.key" style="margin-bottom: 8px">
        <n-checkbox :checked="picked.includes(x.key)" @update:checked="(v: boolean) => toggle(x.key, v)">{{ x.title }} <span class="muted small mono">{{ x.version }}</span></n-checkbox>
      </div>
      <ul class="muted small notes">
        <li v-if="pickedIds.includes('nginx') || pickedIds.includes('apache')">{{ t('store.removeWeb') }}</li>
        <li v-if="pickedIds.includes('php') || pickedIds.includes('node')">{{ t('store.removeRuntime') }}</li>
        <li v-if="alsoPma">{{ t('store.removePma') }}</li>
        <li v-if="pickedIds.includes('docker')">{{ t('store.removeDocker') }}</li>
        <li v-if="pickedIds.includes('mariadb') || pickedIds.includes('postgresql')">{{ t('store.removeDb') }}</li>
      </ul>
      <n-checkbox v-if="pickedIds.includes('mariadb') || pickedIds.includes('postgresql')" v-model:checked="stackPurge">{{ t('store.purgeData') }}</n-checkbox>
      <template #footer><n-button type="error" block :disabled="!picked.length" @click="removeStack">{{ t('store.uninstall') }}</n-button></template>
    </n-modal>
  </div>
</template>

<style scoped>
.stack {
  display: flex;
  flex-direction: column;
  height: 100%;
}
.part {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 6px 0;
}
.actions {
  display: flex;
  flex-direction: column;
  gap: 8px;
  margin-top: auto;
  padding-top: 12px;
}
.notes {
  margin: 12px 0;
  padding-left: 18px;
}
.foot {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-top: 14px;
  padding-top: 12px;
  border-top: 1px solid var(--border);
}
</style>
