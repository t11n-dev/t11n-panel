<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { NButton, NCard, NTabs, NTabPane, NModal, NForm, NFormItem, NInput, NInputGroup, NInputNumber, NSelect, NAlert, NProgress } from 'naive-ui'
import { Mail, Plus, Trash2, Inbox, KeyRound, Forward, Globe } from 'lucide-vue-next'
import PageHeader from '../components/PageHeader.vue'
import EmptyState from '../components/EmptyState.vue'
import StatusBadge from '../components/StatusBadge.vue'
import CopyField from '../components/CopyField.vue'
import Credentials from '../components/Credentials.vue'
import { get, post, put, del, q, formatBytes } from '../api'
import { useUi } from '../composables/ui'
import { t } from '../i18n'

interface DNS { type: string; name: string; value: string; note?: string }
interface Box { address: string; quota_mb: number; used: number }
interface Relay { host: string; port: number; user: string; password?: string }
interface Status {
  installed: boolean; running: boolean; hostname: string; cert_from: string
  domains: { name: string; records: DNS[] }[]; mailboxes: Box[]; aliases: { source: string; dest: string }[]; relay: Relay
}

const router = useRouter()
const { run, confirm } = useUi()
const st = ref<Status | null>(null)
const tab = ref('boxes')
const relay = ref<Relay>({ host: '', port: 587, user: '', password: '' })
async function load() {
  const r = await run(() => get<Status>('/mail'))
  if (!r) return
  st.value = r
  if (r.installed) relay.value = { ...r.relay, port: r.relay.port || 587, password: '' }
}
onMounted(load)
const domains = computed(() => (st.value?.domains ?? []).map((d) => ({ label: '@' + d.name, value: d.name })))

// --- domains ---------------------------------------------------------------
const domOpen = ref(false)
const domain = ref('')
async function addDomain() {
  if (!(await run(() => post('/mail/domains', { address: domain.value }), t('mail.domainAdded')))) return
  domOpen.value = false
  domain.value = ''
  tab.value = 'domains'
  load()
}
async function rmDomain(n: string) {
  if (!(await confirm({ title: t('mail.deleteDomain'), content: t('mail.deleteDomainConfirm', { n }), danger: true }))) return
  await run(() => del('/mail/domains' + q({ address: n })), t('common.deleted'))
  load()
}

// --- mailboxes ---------------------------------------------------------------
const box = ref<{ name: string; domain: string | null; password: string; quota_mb: number; edit: string } | null>(null)
const creds = ref<{ label: string; value: string; secret?: boolean }[] | null>(null)
const newBox = () => (box.value = { name: '', domain: domains.value[0]?.value ?? null, password: '', quota_mb: 1024, edit: '' })
const editBox = (b: Box) => (box.value = { name: '', domain: null, password: '', quota_mb: b.quota_mb, edit: b.address })
async function saveBox() {
  const b = box.value!
  const address = b.edit || `${b.name}@${b.domain}`
  const body = { address, password: b.password, quota_mb: b.quota_mb ?? 0 }
  if (b.edit) {
    if (!(await run(() => put('/mail/boxes', body), t('mail.boxSaved')))) return
  } else {
    const r = await run(() => post<{ password: string }>('/mail/boxes', body), t('mail.boxCreated'))
    if (!r) return
    creds.value = [{ label: t('mail.address'), value: address }, { label: t('login.password'), value: r.password, secret: true }]
  }
  box.value = null
  load()
}
async function rmBox(n: string) {
  if (!(await confirm({ title: t('mail.deleteBox'), content: t('mail.deleteBoxConfirm', { n }), danger: true }))) return
  await run(() => del('/mail/boxes' + q({ address: n })), t('common.deleted'))
  load()
}

// --- aliases -------------------------------------------------------------------
const alias = ref<{ name: string; domain: string | null; dest: string } | null>(null)
async function saveAlias() {
  const a = alias.value!
  if (!(await run(() => post('/mail/aliases', { address: `${a.name}@${a.domain}`, dest: a.dest }), t('mail.aliasSaved')))) return
  alias.value = null
  load()
}
async function rmAlias(n: string) {
  if (!(await confirm({ title: t('mail.deleteAlias'), content: t('mail.deleteAliasConfirm', { n }), danger: true }))) return
  await run(() => del('/mail/aliases' + q({ address: n })), t('common.deleted'))
  load()
}

async function saveRelay() {
  if (await run(() => put('/mail/relay', relay.value), t('mail.relaySaved'))) load()
}
const ports = computed(() => [
  { label: t('mail.in'), port: 993, sec: 'SSL/TLS' },
  { label: t('mail.out'), port: 587, sec: 'STARTTLS' },
  { label: t('mail.out'), port: 465, sec: 'SSL/TLS' },
  { label: t('mail.pop'), port: 995, sec: 'SSL/TLS' },
])
</script>

<template>
  <div class="page">
    <PageHeader :title="t('nav.mail')" :subtitle="t('mail.subtitle')" :icon="Mail">
      <template #meta>
        <div v-if="st?.installed" class="row small" style="margin-top: 6px"><span class="mono muted">{{ st.hostname }}</span><StatusBadge :state="st.running ? 'running' : 'stopped'" /></div>
      </template>
      <template v-if="st?.installed">
        <n-button secondary @click="domOpen = true"><Globe :size="15" style="margin-right: 6px" />{{ t('mail.newDomain') }}</n-button>
        <n-button v-if="domains.length" type="primary" @click="newBox"><Plus :size="16" style="margin-right: 6px" />{{ t('mail.newBox') }}</n-button>
      </template>
    </PageHeader>

    <n-card v-if="st && !st.installed">
      <EmptyState :icon="Mail" :title="t('mail.emptyTitle')" :description="t('mail.emptyDesc')">
        <n-button type="primary" @click="router.push('/store')">{{ t('store.freshButton') }}</n-button>
      </EmptyState>
    </n-card>

    <n-card v-else-if="st && !domains.length">
      <EmptyState :icon="Globe" :title="t('mail.noDomain')" :description="t('mail.noDomainDesc')">
        <n-button type="primary" @click="domOpen = true">{{ t('mail.newDomain') }}</n-button>
      </EmptyState>
    </n-card>

    <n-card v-else-if="st">
      <n-tabs v-model:value="tab" type="line" animated>
        <n-tab-pane name="boxes" :tab="t('mail.boxes')">
          <EmptyState v-if="!st.mailboxes.length" :icon="Inbox" :title="t('mail.noBox')"><n-button type="primary" @click="newBox">{{ t('mail.newBox') }}</n-button></EmptyState>
          <div v-for="b in st.mailboxes" :key="b.address" class="line">
            <div class="icon-tile"><Inbox :size="17" /></div>
            <b class="grow truncate">{{ b.address }}</b>
            <div style="width: 190px">
              <div class="muted small">{{ formatBytes(b.used) }} / {{ b.quota_mb ? formatBytes(b.quota_mb * 1048576) : t('mail.unlimited') }}</div>
              <n-progress v-if="b.quota_mb" type="line" :percentage="Math.min(100, (b.used / (b.quota_mb * 1048576)) * 100)" :show-indicator="false" :height="4" />
            </div>
            <n-button size="small" quaternary :title="t('common.edit')" :aria-label="t('common.edit')" @click="editBox(b)"><KeyRound :size="15" /></n-button>
            <n-button size="small" quaternary type="error" :aria-label="t('common.delete')" @click="rmBox(b.address)"><Trash2 :size="15" /></n-button>
          </div>
        </n-tab-pane>

        <n-tab-pane name="domains" :tab="t('mail.domains')">
          <n-alert type="info" :show-icon="false" style="margin-bottom: 16px">{{ t('mail.dnsHint') }} {{ t('mail.ptr', { h: st.hostname }) }}</n-alert>
          <div v-for="d in st.domains" :key="d.name" style="margin-bottom: 26px">
            <div class="row-between"><b style="font-size: 16px">{{ d.name }}</b><n-button size="small" quaternary type="error" :aria-label="t('common.delete')" @click="rmDomain(d.name)"><Trash2 :size="15" /></n-button></div>
            <div v-for="r in d.records" :key="r.note" class="dns">
              <div><b class="mono">{{ r.type }}</b><div class="muted small">{{ t('mail.dns.' + r.note) }}</div></div>
              <CopyField :value="r.name" /><CopyField :value="r.value" />
            </div>
          </div>
        </n-tab-pane>

        <n-tab-pane name="aliases" :tab="t('mail.aliases')">
          <n-button secondary @click="alias = { name: '', domain: domains[0]!.value, dest: '' }"><Forward :size="15" style="margin-right: 6px" />{{ t('mail.newAlias') }}</n-button>
          <div v-for="a in st.aliases" :key="a.source" class="line">
            <div class="grow"><b>{{ a.source }}</b><div class="muted small">→ {{ a.dest.replaceAll(',', ', ') }}</div></div>
            <n-button size="small" quaternary type="error" :aria-label="t('common.delete')" @click="rmAlias(a.source)"><Trash2 :size="15" /></n-button>
          </div>
        </n-tab-pane>

        <n-tab-pane name="connect" :tab="t('mail.connect')">
          <n-alert v-if="st.cert_from === 'self-signed'" type="warning" :show-icon="false" style="margin-bottom: 16px">
            <div class="row-between">{{ t('mail.selfSigned', { h: st.hostname }) }}<n-button size="small" @click="router.push({ path: '/sites', query: { new: 1, domain: st.hostname } })">{{ t('mail.makeSite') }}</n-button></div>
          </n-alert>
          <p class="muted" style="margin-top: 0">{{ t('mail.loginHint') }}</p>
          <CopyField :value="st.hostname" />
          <div v-for="p in ports" :key="p.port" class="line"><span class="grow">{{ p.label }}</span><b class="mono">{{ p.port }}</b><span class="muted small" style="width: 90px">{{ p.sec }}</span></div>
        </n-tab-pane>

        <n-tab-pane name="relay" :tab="t('mail.sending')">
          <p class="muted" style="margin-top: 0; max-width: 620px">{{ t('mail.relayHint') }}</p>
          <n-form label-placement="top" style="max-width: 460px" @submit.prevent="saveRelay">
            <n-form-item :label="t('mail.relayHost')" :feedback="t('mail.relayDirect')"><n-input v-model:value="relay.host" class="mono" placeholder="smtp.provider.com" /></n-form-item>
            <template v-if="relay.host">
              <n-form-item :label="t('mail.port')" style="margin-top: 14px"><n-input-number v-model:value="relay.port" :min="1" :max="65535" /></n-form-item>
              <n-form-item :label="t('login.username')"><n-input v-model:value="relay.user" autocomplete="off" /></n-form-item>
              <n-form-item :label="t('login.password')"><n-input v-model:value="relay.password" type="password" show-password-on="click" autocomplete="new-password" :placeholder="st.relay.user ? t('mail.keepPassword') : ''" /></n-form-item>
            </template>
            <n-button type="primary" attr-type="submit" style="margin-top: 14px">{{ t('common.save') }}</n-button>
          </n-form>
        </n-tab-pane>
      </n-tabs>
    </n-card>

    <n-modal v-model:show="domOpen" preset="card" :title="t('mail.newDomain')" style="max-width: 440px" :bordered="false">
      <n-form label-placement="top" @submit.prevent="addDomain">
        <n-form-item :label="t('sites.domain')"><n-input v-model:value="domain" class="mono" placeholder="example.com" /></n-form-item>
        <n-button type="primary" block attr-type="submit" :disabled="!domain.includes('.')">{{ t('common.create') }}</n-button>
      </n-form>
    </n-modal>

    <n-modal :show="!!box" preset="card" :title="box?.edit || t('mail.newBox')" style="max-width: 480px" :bordered="false" @update:show="(v: boolean) => !v && (box = null)">
      <n-form v-if="box" label-placement="top" @submit.prevent="saveBox">
        <n-form-item v-if="!box.edit" :label="t('mail.address')">
          <n-input-group><n-input v-model:value="box.name" placeholder="hello" /><n-select v-model:value="box.domain" :options="domains" /></n-input-group>
        </n-form-item>
        <n-form-item :label="box.edit ? t('mail.newPassword') : t('login.password')">
          <n-input v-model:value="box.password" type="password" show-password-on="click" autocomplete="new-password" :placeholder="box.edit ? t('mail.keepPassword') : t('users.autoPw')" />
        </n-form-item>
        <n-form-item :label="t('mail.quota')" :feedback="t('mail.quotaHint')"><n-input-number v-model:value="box.quota_mb" :min="0" :step="512"><template #suffix>MB</template></n-input-number></n-form-item>
        <n-button type="primary" block attr-type="submit" :disabled="!box.edit && !box.name" style="margin-top: 14px">{{ t('common.save') }}</n-button>
      </n-form>
    </n-modal>

    <n-modal :show="!!alias" preset="card" :title="t('mail.newAlias')" style="max-width: 480px" :bordered="false" @update:show="(v: boolean) => !v && (alias = null)">
      <n-form v-if="alias" label-placement="top" @submit.prevent="saveAlias">
        <n-form-item :label="t('mail.address')" :feedback="t('mail.catchAll')">
          <n-input-group><n-input v-model:value="alias.name" placeholder="sales" /><n-select v-model:value="alias.domain" :options="domains" /></n-input-group>
        </n-form-item>
        <n-form-item :label="t('mail.forwardTo')" :feedback="t('mail.forwardHint')" style="margin-top: 14px"><n-input v-model:value="alias.dest" placeholder="me@example.com, team@example.com" /></n-form-item>
        <n-button type="primary" block attr-type="submit" :disabled="!alias.dest" style="margin-top: 14px">{{ t('common.save') }}</n-button>
      </n-form>
    </n-modal>

    <Credentials :items="creds" @close="creds = null" />
  </div>
</template>

<style scoped>
.line {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 11px 0;
  border-bottom: 1px solid var(--border);
}
.line:last-child {
  border-bottom: none;
}
.dns {
  display: grid;
  grid-template-columns: 130px minmax(0, 1fr) minmax(0, 1.6fr);
  gap: 12px;
  align-items: center;
  padding: 8px 0;
}
@media (max-width: 800px) {
  .dns {
    grid-template-columns: 1fr;
  }
}
</style>
