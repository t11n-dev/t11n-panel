<script setup lang="ts">
import { computed, h, onMounted, ref } from 'vue'
import { NButton, NCard, NDataTable, NModal, NForm, NFormItem, NInput, NTag, NSkeleton, NSelect } from 'naive-ui'
import type { DataTableColumns } from 'naive-ui'
import { Database, Plus, Trash2, KeyRound, Download, UserPlus, ExternalLink } from 'lucide-vue-next'
import PageHeader from '../components/PageHeader.vue'
import StatusBadge from '../components/StatusBadge.vue'
import RuntimeBadge from '../components/RuntimeBadge.vue'
import CopyField from '../components/CopyField.vue'
import EmptyState from '../components/EmptyState.vue'
import { get, post, del, formatBytes } from '../api'
import { useUi } from '../composables/ui'
import { t } from '../i18n'

interface Engine { name: string; title: string; installed: boolean; running: boolean; version: string; port: number }
interface DB { name: string; size: number; owner: string }
interface Info { databases: DB[]; users: string[]; grants?: Record<string, string[]> }

const { run, task, confirm } = useUi()
const engines = ref<Engine[] | null>(null)
const active = ref('')
const info = ref<Info>({ databases: [], users: [] })
const loadingInfo = ref(false)

const current = computed(() => engines.value?.find((e) => e.name === active.value))
const sqlEngine = computed(() => active.value !== 'redis')

async function load() {
  engines.value = await get<Engine[]>('/databases').catch(() => [])
  if (!active.value) active.value = engines.value.find((e) => e.installed)?.name ?? 'mariadb'
  loadInfo()
}
async function loadInfo() {
  if (!current.value?.installed || !sqlEngine.value) return (info.value = { databases: [], users: [] })
  loadingInfo.value = true
  info.value = (await get<Info>(`/databases/${active.value}`).catch(() => null)) ?? { databases: [], users: [] }
  loadingInfo.value = false
}
onMounted(load)
function select(n: string) {
  active.value = n
  loadInfo()
}
async function install(e: Engine) {
  await task(() => post(`/databases/${e.name}/install`), t('db.installed', { e: e.title }))
  load()
}

// --- create ----------------------------------------------------------------------
const createOpen = ref(false)
const form = ref({ name: '', user: '', password: '' })
const created = ref<{ name: string; user: string; password: string; host: string; port: number; url: string } | null>(null)
async function create() {
  const r = await run(() => post<typeof created.value>(`/databases/${active.value}`, form.value))
  if (!r) return
  createOpen.value = false
  created.value = r
  loadInfo()
}
async function drop(d: DB) {
  if (!(await confirm({ title: t('db.dropTitle'), content: t('db.dropConfirm', { n: d.name }), danger: true }))) return
  await run(() => del(`/databases/${active.value}/db/${d.name}`), t('db.dropped'))
  loadInfo()
}
async function dropUser(u: string) {
  if (!(await confirm({ title: t('db.dropUserTitle'), content: t('db.dropUserConfirm', { n: u }), danger: true }))) return
  await run(() => del(`/databases/${active.value}/user/${u}`), t('db.userDropped'))
  loadInfo()
}
const newPw = ref<{ user: string; password: string } | null>(null)
const userOpen = ref(false)
const userForm = ref({ user: '', password: '' })
async function createUser() {
  const r = await run(() => post<{ user: string; password: string }>(`/databases/${active.value}/users`, userForm.value), t('db.userCreated'))
  if (!r) return
  userOpen.value = false
  newPw.value = r
  loadInfo()
}
// The select holds the user's databases: grant what was added, revoke what was removed.
async function setGrants(u: string, next: string[]) {
  const old = info.value.grants?.[u] ?? []
  for (const d of next.filter((x) => !old.includes(x))) await run(() => post(`/databases/${active.value}/user/${u}/grant`, { database: d }), t('db.granted'))
  for (const d of old.filter((x) => !next.includes(x))) await run(() => post(`/databases/${active.value}/user/${u}/grant`, { database: d, revoke: true }), t('db.revoked'))
  loadInfo()
}
const pma = ref(false)
get<{ id: string; installed: boolean }[]>('/software').then((l) => (pma.value = !!l.find((x) => x.id === 'phpmyadmin')?.installed)).catch(() => {})
async function openPma() {
  if (!pma.value) {
    if (!(await task(() => post('/software/phpmyadmin/install'), t('store.installed', { n: 'phpMyAdmin' })))) return
    pma.value = true
    return
  }
  const win = window.open('', '_blank')
  const r = await run(() => get<{ url: string }>('/software/phpmyadmin/url'))
  if (r && win) {
    win.opener = null
    win.location.href = r.url
  } else win?.close()
}
async function resetPw(u: string) {
  if (!(await confirm({ title: t('db.resetTitle'), content: t('db.resetConfirm', { n: u }) }))) return
  const r = await run(() => post<{ password: string }>(`/databases/${active.value}/user/${u}/password`))
  if (r) newPw.value = { user: u, password: r.password }
}
async function backupDb(d: DB) {
  await task(() => post('/backups', { kind: 'db-' + active.value, name: d.name }), t('backups.created'))
}

const dbCols = computed<DataTableColumns<DB>>(() => [
  { title: t('common.name'), key: 'name', render: (d) => h('b', { class: 'mono' }, d.name) },
  { title: t('db.owner'), key: 'owner', render: (d) => d.owner || '—' },
  { title: t('common.size'), key: 'size', width: 120, render: (d) => formatBytes(d.size) },
  {
    title: '', key: 'a', width: 110,
    render: (d) => h('div', { class: 'row', style: 'gap:4px;justify-content:flex-end' }, [
      h(NButton, { size: 'small', quaternary: true, title: t('db.backup'), onClick: () => backupDb(d) }, () => h(Download, { size: 15 })),
      h(NButton, { size: 'small', quaternary: true, type: 'error', onClick: () => drop(d) }, () => h(Trash2, { size: 15 })),
    ]),
  },
])
</script>

<template>
  <div class="page">
    <PageHeader :title="t('nav.databases')" :subtitle="t('db.subtitle')" :icon="Database">
      <n-button v-if="engines?.find((e) => e.name === 'mariadb')?.installed" secondary @click="openPma">
        <ExternalLink :size="15" style="margin-right: 6px" />{{ pma ? t('db.openPma') : t('db.installPma') }}
      </n-button>
    </PageHeader>

    <div class="grid grid-3" style="margin-bottom: 18px">
      <template v-if="!engines"><n-card v-for="i in 3" :key="i"><n-skeleton text :repeat="2" /></n-card></template>
      <n-card v-for="e in engines ?? []" :key="e.name" class="hover-card engine" :class="{ sel: active === e.name }" @click="select(e.name)">
        <div class="row">
          <RuntimeBadge :name="e.name" :size="42" />
          <div class="grow">
            <div class="row-between"><b style="font-size: 15px">{{ e.title }}</b><StatusBadge v-if="e.installed" :state="e.running ? 'running' : 'stopped'" /></div>
            <div class="muted small">{{ e.installed ? `${e.version || ''} · :${e.port}` : t('db.notInstalled') }}</div>
          </div>
        </div>
        <n-button v-if="!e.installed" block secondary style="margin-top: 14px" @click.stop="install(e)">{{ t('common.install') }}</n-button>
      </n-card>
    </div>

    <template v-if="current?.installed && sqlEngine">
      <div class="grid" style="grid-template-columns: minmax(0, 2fr) minmax(0, 1fr)">
        <n-card :title="t('db.databases')">
          <template #header-extra>
            <n-button type="primary" size="small" @click="form = { name: '', user: '', password: '' }; createOpen = true"><Plus :size="15" style="margin-right: 4px" />{{ t('db.new') }}</n-button>
          </template>
          <n-data-table :columns="dbCols" :data="info.databases" :loading="loadingInfo" :bordered="false" size="small" />
        </n-card>
        <n-card :title="t('db.users')">
          <template #header-extra>
            <n-button size="small" secondary @click="userForm = { user: '', password: '' }; userOpen = true"><UserPlus :size="15" style="margin-right: 4px" />{{ t('db.newUser') }}</n-button>
          </template>
          <div v-if="!info.users.length" class="muted small">—</div>
          <div v-for="u in info.users" :key="u" class="user-row">
            <div class="grow">
            <span class="mono">{{ u }}</span>
            <n-select
              :value="info.grants?.[u] ?? []" multiple size="small" style="margin-top: 6px" :placeholder="t('db.noAccess')"
              :options="info.databases.map((d) => ({ label: d.name, value: d.name, disabled: d.owner === u }))"
              @update:value="(v: string[]) => setGrants(u, v)"
            />
            </div>
            <n-button size="tiny" quaternary :title="t('db.resetPw')" @click="resetPw(u)"><KeyRound :size="14" /></n-button>
            <n-button size="tiny" quaternary type="error" @click="dropUser(u)"><Trash2 :size="14" /></n-button>
          </div>
        </n-card>
      </div>
    </template>
    <n-card v-else-if="current?.installed && active === 'redis'">
      <EmptyState :icon="Database" :title="t('db.redisTitle')" :description="t('db.redisDesc')" />
      <CopyField value="redis://127.0.0.1:6379" />
    </n-card>

    <n-modal v-model:show="createOpen" preset="card" :title="t('db.new')" style="max-width: 460px" :bordered="false">
      <n-form label-placement="top" @submit.prevent="create">
        <n-form-item :label="t('db.dbName')"><n-input v-model:value="form.name" class="mono" placeholder="myapp" /></n-form-item>
        <n-form-item :label="t('db.user')"><n-input v-model:value="form.user" class="mono" :placeholder="form.name || t('db.sameAsName')" /></n-form-item>
        <n-form-item :label="t('login.password')"><n-input v-model:value="form.password" type="password" show-password-on="click" :placeholder="t('db.autoPassword')" /></n-form-item>
        <n-button type="primary" block attr-type="submit">{{ t('common.create') }}</n-button>
      </n-form>
    </n-modal>

    <n-modal v-model:show="userOpen" preset="card" :title="t('db.newUser')" style="max-width: 440px" :bordered="false">
      <n-form label-placement="top" @submit.prevent="createUser">
        <n-form-item :label="t('db.user')"><n-input v-model:value="userForm.user" class="mono" /></n-form-item>
        <n-form-item :label="t('login.password')"><n-input v-model:value="userForm.password" type="password" show-password-on="click" :placeholder="t('db.autoPassword')" /></n-form-item>
        <n-button type="primary" block attr-type="submit" :disabled="!userForm.user">{{ t('common.create') }}</n-button>
      </n-form>
    </n-modal>

    <n-modal :show="!!created" preset="card" :title="t('db.createdTitle')" style="max-width: 560px" :bordered="false" @update:show="(v: boolean) => !v && (created = null)">
      <template v-if="created">
        <p class="muted small" style="margin-top: 0">{{ t('db.createdHint') }}</p>
        <div class="stack" style="gap: 10px">
          <div><div class="label">{{ t('db.user') }}</div><CopyField :value="created.user" /></div>
          <div><div class="label">{{ t('login.password') }}</div><CopyField :value="created.password" secret /></div>
          <div><div class="label">{{ t('db.connUrl') }}</div><CopyField :value="created.url" secret /></div>
        </div>
        <n-tag size="small" :bordered="false" style="margin-top: 12px">{{ created.host }}:{{ created.port }}</n-tag>
      </template>
    </n-modal>

    <n-modal :show="!!newPw" preset="card" :title="t('db.newPassword')" style="max-width: 460px" :bordered="false" @update:show="(v: boolean) => !v && (newPw = null)">
      <p class="muted small" style="margin-top: 0">{{ newPw?.user }}</p>
      <CopyField v-if="newPw" :value="newPw.password" secret />
    </n-modal>
  </div>
</template>

<style scoped>
.engine.sel {
  border-color: var(--brand-a) !important;
  box-shadow: 0 0 0 1px var(--brand-a);
}
.user-row {
  display: flex;
  align-items: center;
  gap: 4px;
  padding: 7px 0;
  border-bottom: 1px solid var(--border);
}
.user-row:last-child {
  border-bottom: none;
}
</style>
