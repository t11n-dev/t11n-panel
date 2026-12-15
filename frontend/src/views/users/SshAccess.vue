<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { NButton, NCard, NModal, NForm, NFormItem, NInput, NInputNumber, NSelect, NSwitch, NTag, NCheckbox } from 'naive-ui'
import { Plus, KeyRound, Trash2, Lock, LockOpen, SquareTerminal, Key as KeyIcon } from 'lucide-vue-next'
import EmptyState from '../../components/EmptyState.vue'
import StatusBadge from '../../components/StatusBadge.vue'
import Credentials from '../../components/Credentials.vue'
import { get, post, put, del } from '../../api'
import { useUi } from '../../composables/ui'
import { t } from '../../i18n'

interface Config { installed: boolean; running: boolean; port: number; password_auth: boolean; permit_root_login: string; pubkey_auth: boolean }
interface U { name: string; uid: number; home: string; sudo: boolean; keys: number; locked: boolean }
interface K { type: string; comment: string; fingerprint: string }

const { run, task, confirm } = useUi()
const cfg = ref<Config | null>(null)
const savedPort = ref(22)
const users = ref<U[]>([])
async function load() {
  const r = await run(() => get<{ config: Config; users: U[] }>('/ssh'))
  if (!r) return
  cfg.value = r.config
  savedPort.value = r.config.port
  users.value = r.users
}
onMounted(load)
const host = window.location.hostname
const cmd = (u: string) => `ssh ${savedPort.value === 22 ? '' : `-p ${savedPort.value} `}${u}@${host}`

async function saveConfig() {
  const c = cfg.value!
  if (!(await confirm({ title: t('ssh.server'), content: t('ssh.saveConfirm', { p: c.port }) }))) return
  await run(() => put('/ssh', c), t('ssh.saved'))
  load()
}
const install = () => task(() => post('/software/ssh/install'), t('store.installed', { n: 'SSH' })).then(load)

// --- users -------------------------------------------------------------------
const form = ref<{ name: string; password: string; key: string; sudo: boolean } | null>(null)
const creds = ref<{ label: string; value: string; secret?: boolean }[] | null>(null)
async function create() {
  const r = await run(() => post<{ name: string; password: string }>('/ssh/users', form.value!), t('users.created'))
  if (!r) return
  form.value = null
  creds.value = [{ label: t('ssh.connect'), value: cmd(r.name) }]
  if (r.password) creds.value.push({ label: t('login.password'), value: r.password, secret: true })
  load()
}
const pw = ref<{ name: string; password: string } | null>(null)
async function savePw() {
  if (await run(() => put(`/ssh/users/${pw.value!.name}`, { password: pw.value!.password }), t('users.pwSaved'))) pw.value = null
}
const update = (u: U, body: object) => run(() => put(`/ssh/users/${u.name}`, body), t('common.saved')).then(load)
const removing = ref<U | null>(null)
const home = ref(false)
async function remove() {
  const u = removing.value!
  removing.value = null
  await run(() => del(`/ssh/users/${u.name}?home=${home.value ? 1 : 0}`), t('users.deleted'))
  load()
}

// --- keys ----------------------------------------------------------------------
const keysOf = ref<string | null>(null)
const keys = ref<K[]>([])
const newKey = ref('')
async function openKeys(n: string) {
  keys.value = (await run(() => get<K[]>(`/ssh/users/${n}/keys`))) ?? []
  newKey.value = ''
  keysOf.value = n
}
async function addKey() {
  if (await run(() => post(`/ssh/users/${keysOf.value}/keys`, { key: newKey.value }), t('ssh.keyAdded'))) {
    openKeys(keysOf.value!)
    load()
  }
}
async function rmKey(i: number) {
  await run(() => del(`/ssh/users/${keysOf.value}/keys/${i}`), t('ssh.keyDeleted'))
  openKeys(keysOf.value!)
  load()
}
</script>

<template>
  <n-card v-if="cfg && !cfg.installed">
    <EmptyState :icon="SquareTerminal" :title="t('ssh.notInstalled')" :description="t('ssh.notInstalledDesc')"><n-button type="primary" @click="install">{{ t('common.install') }}</n-button></EmptyState>
  </n-card>
  <div v-else-if="cfg" class="layout">
    <n-card :title="t('ssh.users')">
      <template #header-extra><n-button type="primary" size="small" @click="form = { name: '', password: '', key: '', sudo: false }"><Plus :size="15" style="margin-right: 4px" />{{ t('users.new') }}</n-button></template>
      <div class="muted small" style="margin-bottom: 8px">{{ t('ssh.usersHint') }}</div>
      <div v-for="u in users" :key="u.name" class="row line">
        <div class="grow">
          <div class="row" style="gap: 8px">
            <b class="mono">{{ u.name }}</b>
            <n-tag v-if="u.sudo" size="small" type="warning" round :bordered="false">sudo</n-tag>
            <n-tag v-if="u.locked" size="small" type="error" round :bordered="false">{{ t('ssh.locked') }}</n-tag>
          </div>
          <div class="muted small mono">{{ cmd(u.name) }}</div>
        </div>
        <n-button size="small" quaternary :title="t('ssh.keys')" @click="openKeys(u.name)"><KeyIcon :size="15" style="margin-right: 4px" />{{ u.keys }}</n-button>
        <n-button size="small" quaternary :title="t('users.setPassword')" :aria-label="t('users.setPassword')" @click="pw = { name: u.name, password: '' }"><KeyRound :size="15" /></n-button>
        <template v-if="u.uid !== 0">
          <n-switch size="small" :value="u.sudo" :title="t('ssh.sudo')" :aria-label="t('ssh.sudo')" @update:value="(v: boolean) => update(u, { sudo: v })" />
          <n-button size="small" quaternary :title="u.locked ? t('ssh.unlock') : t('ssh.lock')" :aria-label="u.locked ? t('ssh.unlock') : t('ssh.lock')" @click="update(u, { locked: !u.locked })"><component :is="u.locked ? LockOpen : Lock" :size="15" /></n-button>
          <n-button size="small" quaternary type="error" :aria-label="t('users.delete')" @click="home = false; removing = u"><Trash2 :size="15" /></n-button>
        </template>
      </div>
    </n-card>

    <n-card :title="t('ssh.server')">
      <template #header-extra><StatusBadge :state="cfg.running ? 'running' : 'stopped'" /></template>
      <n-form label-placement="top">
        <n-form-item :label="t('ssh.port')"><n-input-number v-model:value="cfg.port" :min="1" :max="65535" style="width: 100%" /></n-form-item>
        <n-form-item :label="t('ssh.root')">
          <n-select v-model:value="cfg.permit_root_login" :options="[{ label: t('ssh.root.yes'), value: 'yes' }, { label: t('ssh.root.key'), value: 'prohibit-password' }, { label: t('ssh.root.no'), value: 'no' }]" />
        </n-form-item>
        <div class="row-between" style="margin-bottom: 20px">
          <div><b>{{ t('ssh.passwordAuth') }}</b><div class="muted small">{{ t('ssh.passwordAuthHint') }}</div></div>
          <n-switch v-model:value="cfg.password_auth" />
        </div>
        <n-button type="primary" block @click="saveConfig">{{ t('common.save') }}</n-button>
      </n-form>
    </n-card>
  </div>

  <n-modal :show="!!form" preset="card" :title="t('users.new')" style="max-width: 500px" :bordered="false" @update:show="(v: boolean) => !v && (form = null)">
    <n-form v-if="form" label-placement="top" @submit.prevent="create">
      <n-form-item :label="t('login.username')"><n-input v-model:value="form.name" class="mono" autocomplete="off" /></n-form-item>
      <n-form-item :label="`${t('ssh.key')} (${t('common.optional')})`"><n-input v-model:value="form.key" type="textarea" :rows="3" class="mono" :placeholder="t('ssh.keyPlaceholder')" /></n-form-item>
      <n-form-item :label="t('login.password')"><n-input v-model:value="form.password" type="password" show-password-on="click" autocomplete="new-password" :placeholder="form.key ? t('common.optional') : t('users.autoPw')" /></n-form-item>
      <n-checkbox v-model:checked="form.sudo" style="margin-bottom: 18px">{{ t('ssh.sudo') }}</n-checkbox>
      <n-button type="primary" block attr-type="submit" :disabled="!form.name">{{ t('common.create') }}</n-button>
    </n-form>
  </n-modal>

  <n-modal :show="!!pw" preset="card" :title="`${t('users.setPassword')}: ${pw?.name}`" style="max-width: 420px" :bordered="false" @update:show="(v: boolean) => !v && (pw = null)">
    <n-form v-if="pw" @submit.prevent="savePw">
      <n-form-item :show-label="false"><n-input v-model:value="pw.password" type="password" show-password-on="click" autocomplete="new-password" /></n-form-item>
      <n-button type="primary" block attr-type="submit" :disabled="pw.password.length < 8">{{ t('common.save') }}</n-button>
    </n-form>
  </n-modal>

  <n-modal :show="!!keysOf" preset="card" :title="`${t('ssh.keys')}: ${keysOf}`" style="max-width: 620px" :bordered="false" @update:show="(v: boolean) => !v && (keysOf = null)">
    <div v-if="!keys.length" class="muted small">{{ t('ssh.noKeys') }}</div>
    <div v-for="(k, i) in keys" :key="i" class="row line">
      <div class="grow"><b>{{ k.comment || k.type }}</b><div class="muted small mono truncate">{{ k.fingerprint }}</div></div>
      <n-button size="small" quaternary type="error" :aria-label="t('common.delete')" @click="rmKey(i)"><Trash2 :size="15" /></n-button>
    </div>
    <n-input v-model:value="newKey" type="textarea" :rows="3" class="mono" :placeholder="t('ssh.keyPlaceholder')" style="margin: 14px 0" />
    <n-button type="primary" block :disabled="!newKey" @click="addKey">{{ t('ssh.addKey') }}</n-button>
  </n-modal>

  <n-modal :show="!!removing" preset="card" :title="t('users.delete')" style="max-width: 420px" :bordered="false" @update:show="(v: boolean) => !v && (removing = null)">
    <p style="margin-top: 0">{{ t('users.deleteConfirm', { n: removing?.name ?? '' }) }}</p>
    <n-checkbox v-model:checked="home">{{ t('ssh.removeHome') }}</n-checkbox>
    <template #footer><n-button type="error" block @click="remove">{{ t('common.delete') }}</n-button></template>
  </n-modal>
  <Credentials :items="creds" @close="creds = null" />
</template>

<style scoped>
.layout {
  display: grid;
  grid-template-columns: minmax(0, 2fr) minmax(280px, 1fr);
  gap: 16px;
  align-items: start;
}
.line {
  padding: 11px 0;
  border-top: 1px solid var(--border);
}
@media (max-width: 1000px) {
  .layout {
    grid-template-columns: 1fr;
  }
}
</style>
