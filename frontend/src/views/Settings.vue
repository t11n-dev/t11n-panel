<script setup lang="ts">
import { computed, h, onMounted, ref } from 'vue'
import { useRoute } from 'vue-router'
import { NButton, NCard, NTabs, NTabPane, NForm, NFormItem, NInput, NDataTable, NTag, NAlert, NModal, NSpin } from 'naive-ui'
import type { DataTableColumns } from 'naive-ui'
import { Settings, ShieldCheck, KeyRound, ArrowUpCircle, LogOut, Mail, Sparkles, ExternalLink } from 'lucide-vue-next'
import QRCode from 'qrcode'
import PageHeader from '../components/PageHeader.vue'
import CopyField from '../components/CopyField.vue'
import AppLogo from '../components/AppLogo.vue'
import { get, post, put, fetchMe, formatDate, timeAgo, newerVersion } from '../api'
import { session } from '../session'
import { useUi } from '../composables/ui'
import { follow } from '../tasks'
import type { TaskRef } from '../tasks'
import { t, locale } from '../i18n'

interface Sett { acme_email: string; version: string; port: number; entrance: string; hostname: string; tls: boolean }
interface Audit { id: number; user: string; action: string; target: string; ip: string; created_at: string }
interface Rel { tag: string; name: string; notes: string; published: string; url: string }

const route = useRoute()
const { run, confirm, message } = useUi()
const tab = ref(String(route.query.tab ?? 'account'))
const s = ref<Sett>()
const me = ref<{ totp?: boolean; sessions?: number }>({})

onMounted(async () => {
  s.value = await get<Sett>('/settings').catch(() => undefined)
  me.value = (await fetchMe()) ?? {}
  if (tab.value === 'panel') checkUpdate()
})

// --- password -------------------------------------------------------------------------------
const pw = ref({ current: '', next: '', confirm: '' })
const pwStrength = computed(() => {
  const p = pw.value.next
  let n = 0
  if (p.length >= 10) n++
  if (p.length >= 14) n++
  if (/[A-Z]/.test(p) && /[a-z]/.test(p)) n++
  if (/\d/.test(p)) n++
  if (/[^A-Za-z0-9]/.test(p)) n++
  return n
})
async function changePassword() {
  if (pw.value.next.length < 10) return message.error(t('account.pwTooShort'))
  if (pw.value.next !== pw.value.confirm) return message.error(t('account.pwMismatch'))
  const ok = await run(() => post('/auth/password', { current: pw.value.current, new: pw.value.next }), t('account.pwChanged'))
  if (ok !== undefined) pw.value = { current: '', next: '', confirm: '' }
}

// --- 2FA -------------------------------------------------------------------------------------
const totp = ref<{ open: boolean; secret: string; qr: string; code: string }>({ open: false, secret: '', qr: '', code: '' })
async function setupTotp() {
  const r = await run(() => post<{ secret: string; url: string }>('/auth/totp/setup'))
  if (!r) return
  const qr = await QRCode.toDataURL(r.url, { margin: 1, width: 220, color: { dark: '#0b0d12', light: '#ffffff' } })
  totp.value = { open: true, secret: r.secret, qr, code: '' }
}
async function enableTotp() {
  const ok = await run(() => post('/auth/totp/enable', { secret: totp.value.secret, code: totp.value.code }), t('settings.totpOn'))
  if (ok === undefined) return
  totp.value.open = false
  me.value.totp = true
  session.totp = true
}
const disablePw = ref('')
async function disableTotp() {
  const ok = await run(() => post('/auth/totp/disable', { password: disablePw.value }), t('settings.totpOff'))
  if (ok === undefined) return
  disablePw.value = ''
  me.value.totp = false
}
async function revoke() {
  if (!(await confirm({ title: t('settings.revokeTitle'), content: t('settings.revokeConfirm') }))) return
  await run(() => post('/auth/sessions/revoke'), t('settings.revoked'))
  me.value = (await fetchMe()) ?? {}
}

// --- general --------------------------------------------------------------------------------------
async function saveGeneral() {
  await run(() => put('/settings', { acme_email: s.value?.acme_email ?? '' }), t('common.saved'))
}
const panelUrl = computed(() => (s.value ? `${s.value.tls ? 'https' : 'http'}://${location.hostname}:${s.value.port}/${s.value.entrance}` : ''))

// --- update ----------------------------------------------------------------------------------------
const upd = ref<{ loading: boolean; current: string; latest: Rel | null; error: string }>({ loading: false, current: '', latest: null, error: '' })
const hasUpdate = computed(() => newerVersion(upd.value.latest?.tag, upd.value.current))
async function checkUpdate() {
  upd.value.loading = true
  upd.value.error = ''
  try {
    const r = await get<{ current: string; latest: Rel }>('/update')
    upd.value.current = r.current
    upd.value.latest = r.latest
  } catch (e) {
    upd.value.error = (e as Error).message
  } finally {
    upd.value.loading = false
  }
}
async function applyUpdate() {
  if (!(await confirm({ title: t('update.title'), content: t('update.confirm', { v: upd.value.latest?.tag ?? '' }) }))) return
  const ref_ = await run(() => post<TaskRef>('/update'))
  if (!ref_) return
  const res = await follow(ref_)
  if (res.status !== 'success') return
  message.success(t('update.restarting'))
  // The services restart a few seconds after the task ends; wait, then reload.
  const want = upd.value.latest?.tag
  const started = Date.now()
  const tick = async () => {
    const m = await fetchMe().catch(() => null)
    if (m?.version === want || Date.now() - started > 90000) return location.reload()
    setTimeout(tick, 2000)
  }
  setTimeout(tick, 5000)
}

// --- audit -------------------------------------------------------------------------------------------
const audit = ref<Audit[]>([])
async function loadAudit() {
  audit.value = await get<Audit[]>('/settings/audit?limit=300').catch(() => [])
}
const auditCols = computed<DataTableColumns<Audit>>(() => [
  { title: t('settings.when'), key: 'created_at', width: 190, render: (a) => h('span', { title: formatDate(a.created_at) }, timeAgo(a.created_at, locale.value)) },
  { title: t('common.user'), key: 'user', width: 110 },
  { title: t('settings.action'), key: 'action', width: 170, render: (a) => h(NTag, { size: 'small', bordered: false, type: a.action.includes('fail') ? 'error' : a.action.includes('delete') ? 'warning' : 'default' }, () => a.action) },
  { title: t('settings.target'), key: 'target', ellipsis: { tooltip: true }, render: (a) => h('span', { class: 'mono small' }, a.target || '—') },
  { title: 'IP', key: 'ip', width: 150, render: (a) => h('span', { class: 'mono small muted' }, a.ip) },
])
function onTab(v: string) {
  tab.value = v
  if (v === 'audit' && !audit.value.length) loadAudit()
  if (v === 'panel' && !upd.value.current) checkUpdate()
}
</script>

<template>
  <div class="page">
    <PageHeader :title="t('nav.settings')" :subtitle="t('settings.subtitle')" :icon="Settings" />
    <n-tabs :value="tab" type="line" animated @update:value="onTab">
      <n-tab-pane name="account" :tab="t('settings.account')">
        <div class="grid grid-2">
          <n-card>
            <template #header><div class="row"><KeyRound :size="18" />{{ t('account.changePassword') }}</div></template>
            <n-form label-placement="top" @submit.prevent="changePassword">
              <n-form-item :label="t('account.currentPassword')"><n-input v-model:value="pw.current" type="password" show-password-on="click" autocomplete="current-password" /></n-form-item>
              <n-form-item :label="t('account.newPassword')">
                <div style="width: 100%">
                  <n-input v-model:value="pw.next" type="password" show-password-on="click" autocomplete="new-password" />
                  <div class="strength"><i v-for="i in 5" :key="i" :class="{ on: i <= pwStrength, weak: pwStrength < 3 }" /></div>
                </div>
              </n-form-item>
              <n-form-item :label="t('account.confirmPassword')"><n-input v-model:value="pw.confirm" type="password" show-password-on="click" autocomplete="new-password" /></n-form-item>
              <n-button type="primary" attr-type="submit" :disabled="!pw.current || !pw.next">{{ t('account.changePassword') }}</n-button>
              <p class="muted small">{{ t('account.pwNote') }}</p>
            </n-form>
          </n-card>
          <div class="stack" style="gap: 16px">
            <n-card>
              <template #header><div class="row"><ShieldCheck :size="18" />{{ t('settings.totp') }}</div></template>
              <template #header-extra><n-tag :type="me.totp ? 'success' : 'default'" :bordered="false" size="small">{{ me.totp ? t('state.enabled') : t('state.disabled') }}</n-tag></template>
              <p class="muted small" style="margin-top: 0">{{ t('settings.totpHint') }}</p>
              <n-button v-if="!me.totp" type="primary" @click="setupTotp">{{ t('settings.totpSetup') }}</n-button>
              <div v-else class="row">
                <n-input v-model:value="disablePw" type="password" :placeholder="t('login.password')" style="max-width: 240px" />
                <n-button type="error" ghost :disabled="!disablePw" @click="disableTotp">{{ t('settings.totpDisable') }}</n-button>
              </div>
            </n-card>
            <n-card>
              <template #header><div class="row"><LogOut :size="18" />{{ t('settings.sessions') }}</div></template>
              <p class="muted small" style="margin-top: 0">{{ t('settings.sessionsHint', { n: me.sessions ?? 1 }) }}</p>
              <n-button :disabled="(me.sessions ?? 1) <= 1" @click="revoke">{{ t('settings.revokeOthers') }}</n-button>
            </n-card>
          </div>
        </div>
      </n-tab-pane>

      <n-tab-pane name="general" :tab="t('settings.general')">
        <div class="grid grid-2" v-if="s">
          <n-card>
            <template #header><div class="row"><Mail :size="18" />Let's Encrypt</div></template>
            <n-form label-placement="top" @submit.prevent="saveGeneral">
              <n-form-item :label="t('settings.acmeEmail')"><n-input v-model:value="s.acme_email" placeholder="you@example.com" /></n-form-item>
              <p class="muted small" style="margin-top: -8px">{{ t('settings.acmeHint') }}</p>
              <n-button type="primary" attr-type="submit">{{ t('common.save') }}</n-button>
            </n-form>
          </n-card>
          <n-card :title="t('settings.access')">
            <div class="stack" style="gap: 12px">
              <div><div class="label">{{ t('settings.panelUrl') }}</div><CopyField :value="panelUrl" secret /></div>
              <div class="kv">
                <span>{{ t('dash.hostname') }}</span><b>{{ s.hostname }}</b>
                <span>{{ t('svc.port') }}</span><b class="mono">{{ s.port }}</b>
                <span>TLS</span><b>{{ s.tls ? t('settings.tlsOn') : t('settings.tlsOff') }}</b>
              </div>
              <n-alert type="info" :show-icon="false">{{ t('settings.cliHint') }} <code>sudo t11n info</code></n-alert>
            </div>
          </n-card>
        </div>
      </n-tab-pane>

      <n-tab-pane name="panel" :tab="t('settings.panel')">
        <n-card class="update-card">
          <div class="row" style="gap: 20px; align-items: flex-start">
            <AppLogo :size="56" :wordmark="false" />
            <div class="grow">
              <h2>t11n panel <span class="muted mono" style="font-size: 15px">{{ upd.current || s?.version }}</span></h2>
              <div v-if="upd.loading" class="row muted small"><n-spin :size="14" />{{ t('update.checking') }}</div>
              <template v-else-if="hasUpdate && upd.latest">
                <div class="new"><Sparkles :size="16" />{{ t('update.available', { v: upd.latest.tag }) }} · <span class="muted">{{ formatDate(upd.latest.published) }}</span></div>
                <pre v-if="upd.latest.notes" class="notes">{{ upd.latest.notes }}</pre>
              </template>
              <div v-else-if="upd.error" class="muted small">{{ upd.error }}</div>
              <div v-else-if="upd.current" class="muted small">{{ t('update.latest') }}</div>
              <div class="row" style="margin-top: 16px">
                <n-button v-if="hasUpdate" type="primary" size="large" @click="applyUpdate"><ArrowUpCircle :size="18" style="margin-right: 8px" />{{ t('update.now', { v: upd.latest?.tag ?? '' }) }}</n-button>
                <n-button :loading="upd.loading" @click="checkUpdate">{{ t('update.check') }}</n-button>
                <a v-if="upd.latest?.url" :href="upd.latest.url" target="_blank" rel="noopener" class="muted small row" style="gap: 4px">{{ t('update.releaseNotes') }} <ExternalLink :size="12" /></a>
              </div>
              <p class="muted small">{{ t('update.hint') }}</p>
            </div>
          </div>
        </n-card>
      </n-tab-pane>

      <n-tab-pane name="audit" :tab="t('settings.audit')">
        <n-card content-style="padding: 0"><n-data-table :columns="auditCols" :data="audit" :bordered="false" :max-height="'calc(100vh - 300px)'" virtual-scroll /></n-card>
      </n-tab-pane>
    </n-tabs>

    <n-modal v-model:show="totp.open" preset="card" :title="t('settings.totpSetup')" style="max-width: 460px" :bordered="false">
      <ol class="steps">
        <li>{{ t('settings.totpStep1') }}</li>
        <li>{{ t('settings.totpStep2') }}</li>
      </ol>
      <div class="qr"><img :src="totp.qr" alt="QR" width="220" height="220" /></div>
      <CopyField :value="totp.secret" />
      <n-input v-model:value="totp.code" maxlength="6" placeholder="123456" class="mono" style="margin-top: 14px" inputmode="numeric" @keyup.enter="enableTotp" />
      <template #footer><n-button type="primary" block :disabled="totp.code.length !== 6" @click="enableTotp">{{ t('settings.totpVerify') }}</n-button></template>
    </n-modal>
  </div>
</template>

<style scoped>
.strength {
  display: grid;
  grid-template-columns: repeat(5, 1fr);
  gap: 4px;
  margin-top: 8px;
}
.strength i {
  height: 4px;
  border-radius: 4px;
  background: var(--border);
}
.strength i.on {
  background: #10b981;
}
.strength i.on.weak {
  background: #f59e0b;
}
.kv {
  display: grid;
  grid-template-columns: 110px 1fr;
  gap: 8px 14px;
  font-size: 13.5px;
}
.kv span {
  color: var(--muted);
}
.update-card h2 {
  margin: 0 0 8px;
  font-size: 22px;
}
.new {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  font-weight: 600;
  color: var(--brand-a);
}
.notes {
  white-space: pre-wrap;
  font-family: var(--mono);
  font-size: 12.5px;
  background: var(--surface-2);
  padding: 12px 14px;
  border-radius: 10px;
  max-height: 260px;
  overflow: auto;
}
.steps {
  padding-left: 18px;
  margin-top: 0;
  line-height: 1.7;
}
.qr {
  display: grid;
  place-items: center;
  padding: 14px;
  background: #fff;
  border-radius: 14px;
  margin: 8px auto 14px;
  width: fit-content;
}
</style>
