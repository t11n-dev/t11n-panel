<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { NButton, NCard, NModal, NForm, NFormItem, NInput, NSelect, NAlert } from 'naive-ui'
import { Plus, KeyRound, Trash2, FolderSync } from 'lucide-vue-next'
import EmptyState from '../../components/EmptyState.vue'
import StatusBadge from '../../components/StatusBadge.vue'
import Credentials from '../../components/Credentials.vue'
import { get, post, del } from '../../api'
import type { AppItem, SiteItem } from '../../types'
import { useUi } from '../../composables/ui'
import { t } from '../../i18n'

interface Acc { name: string; owner: string; dir: string }
const { run, task, confirm } = useUi()
const st = ref<{ installed: boolean; running: boolean; accounts: Acc[] } | null>(null)
const targets = ref<{ label: string; value: string }[]>([])
const creds = ref<{ label: string; value: string; secret?: boolean }[] | null>(null)
async function load() {
  st.value = (await run(() => get<NonNullable<typeof st.value>>('/ftp'))) ?? null
  const [s, a] = await Promise.all([
    get<{ sites: SiteItem[] }>('/sites').catch(() => ({ sites: [] as SiteItem[] })),
    get<AppItem[]>('/apps').catch(() => [] as AppItem[]),
  ])
  targets.value = [
    ...s.sites.filter((x) => x.dir).map((x) => ({ label: `${x.spec.domains[0]} — ${x.dir}`, value: 'site-' + x.spec.name })),
    ...a.map((x) => ({ label: `${x.spec.name} — /srv/apps/${x.spec.name}`, value: 'app-' + x.spec.name })),
  ]
}
onMounted(load)
const install = () => task(() => post('/software/ftp/install'), t('store.installed', { n: 'FTP' })).then(load)

interface Result { name: string; password: string; host: string; port: number }
const show = (r: Result) => (creds.value = [
  { label: 'Host', value: `${r.host}:${r.port}` }, { label: t('login.username'), value: r.name }, { label: t('login.password'), value: r.password, secret: true },
])
const form = ref<{ name: string; password: string; owner: string | null } | null>(null)
const canSave = computed(() => !!form.value?.name && !!form.value.owner)
async function create() {
  const r = await run(() => post<Result>('/ftp', form.value!), t('users.created'))
  if (!r) return
  form.value = null
  show(r)
  load()
}
async function reset(a: Acc) {
  if (!(await confirm({ title: t('db.resetTitle'), content: t('db.resetConfirm', { n: a.name }) }))) return
  const r = await run(() => post<Result>(`/ftp/${a.name}/password`, {}))
  if (r) show(r)
}
async function remove(a: Acc) {
  if (!(await confirm({ title: t('users.delete'), content: t('users.deleteConfirm', { n: a.name }), danger: true }))) return
  await run(() => del(`/ftp/${a.name}`), t('users.deleted'))
  load()
}
</script>

<template>
  <n-card v-if="st && !st.installed">
    <EmptyState :icon="FolderSync" :title="t('ftp.notInstalled')" :description="t('ftp.notInstalledDesc')"><n-button type="primary" @click="install">{{ t('common.install') }}</n-button></EmptyState>
  </n-card>
  <n-card v-else-if="st">
    <div class="row-between" style="margin-bottom: 10px">
      <div class="row"><StatusBadge :state="st.running ? 'running' : 'stopped'" /><span class="muted small">{{ t('ftp.hint') }}</span></div>
      <n-button type="primary" :disabled="!targets.length" @click="form = { name: '', password: '', owner: targets[0]?.value ?? null }"><Plus :size="16" style="margin-right: 6px" />{{ t('users.new') }}</n-button>
    </div>
    <n-alert v-if="!targets.length" type="info" :show-icon="false">{{ t('ftp.noTargets') }}</n-alert>
    <div v-else-if="!st.accounts.length" class="muted small">{{ t('ftp.none') }}</div>
    <div v-for="a in st.accounts" :key="a.name" class="row" style="padding: 11px 0; border-top: 1px solid var(--border)">
      <div class="grow"><b class="mono">{{ a.name }}</b><div class="muted small mono truncate">{{ a.dir }}</div></div>
      <n-button size="small" quaternary :title="t('db.resetPw')" :aria-label="t('db.resetPw')" @click="reset(a)"><KeyRound :size="15" /></n-button>
      <n-button size="small" quaternary type="error" :aria-label="t('users.delete')" @click="remove(a)"><Trash2 :size="15" /></n-button>
    </div>

    <n-modal :show="!!form" preset="card" :title="t('users.new')" style="max-width: 500px" :bordered="false" @update:show="(v: boolean) => !v && (form = null)">
      <n-form v-if="form" label-placement="top" @submit.prevent="create">
        <n-form-item :label="t('ftp.pick')"><n-select v-model:value="form.owner" :options="targets" filterable /></n-form-item>
        <n-form-item :label="t('login.username')"><n-input v-model:value="form.name" class="mono" autocomplete="off" /></n-form-item>
        <n-form-item :label="t('login.password')"><n-input v-model:value="form.password" type="password" show-password-on="click" autocomplete="new-password" :placeholder="t('users.autoPw')" /></n-form-item>
        <n-button type="primary" block attr-type="submit" :disabled="!canSave">{{ t('common.create') }}</n-button>
      </n-form>
    </n-modal>
    <Credentials :items="creds" @close="creds = null" />
  </n-card>
</template>
