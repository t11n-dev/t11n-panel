<script setup lang="ts">
import { computed, h, onMounted, ref } from 'vue'
import { useRoute } from 'vue-router'
import {
  NButton, NCard, NDataTable, NDrawer, NDrawerContent, NForm, NFormItem, NInput, NInputNumber, NSelect, NSwitch, NDynamicTags,
  NTag, NModal, NTabs, NTabPane, NDropdown, NAlert, NCheckbox,
} from 'naive-ui'
import type { DataTableColumns } from 'naive-ui'
import { Globe, Plus, Lock, LockOpen, ArrowRightLeft, FileCode2, FolderTree, MoreHorizontal, ExternalLink } from 'lucide-vue-next'
import PageHeader from '../components/PageHeader.vue'
import EmptyState from '../components/EmptyState.vue'
import RuntimeBadge from '../components/RuntimeBadge.vue'
import StatusBadge from '../components/StatusBadge.vue'
import LogViewer from '../components/LogViewer.vue'
import { get, post, put, del, toMs } from '../api'
import type { RtVersion, SiteItem, SiteSpec } from '../types'
import { useUi } from '../composables/ui'
import { t } from '../i18n'
import { useRouter } from 'vue-router'

const route = useRoute()
const router = useRouter()
const { run, task, confirm } = useUi()
const sites = ref<SiteItem[]>([])
const web = ref<{ installed: boolean; running: boolean; server: string } | null>(null)
const phpVersions = ref<string[]>([])

const siteDir = (s: SiteItem) => `${s.dir || '/srv/www/' + s.spec.domains[0]}/${s.spec.root}`.replace(/\/+$/, '')

async function load() {
  const r = await get<{ sites: SiteItem[]; web: { installed: boolean; running: boolean; server: string } }>('/sites').catch(() => null)
  if (r) {
    sites.value = r.sites
    web.value = r.web
  }
}
onMounted(async () => {
  await load()
  const rt = await get<Record<string, RtVersion[]>>('/runtimes/installed').catch(() => ({}) as Record<string, RtVersion[]>)
  phpVersions.value = (rt.php ?? []).map((v) => v.version)
  if (route.query.new && web.value?.installed) {
    openEdit()
    form.value.name = String(route.query.name ?? '')
    if (route.query.upstream) form.value.upstream = String(route.query.upstream)
    else form.value.type = 'static'
    if (route.query.domain) form.value.domains = [String(route.query.domain)]
    router.replace({ query: {} })
  }
})

// --- create / edit -------------------------------------------------------------
const empty = (): SiteSpec => ({ name: '', domains: [], type: 'proxy', upstream: 'http://127.0.0.1:3000', root: 'public_html', php_version: '', ssl: true, force_https: true, max_body_mb: 64 })
const drawer = ref(false)
const editing = ref(false)
const form = ref<SiteSpec>(empty())
function openEdit(s?: SiteItem) {
  editing.value = !!s
  form.value = s ? JSON.parse(JSON.stringify(s.spec)) : empty()
  if (!s && phpVersions.value.length) form.value.php_version = phpVersions.value[0]!
  drawer.value = true
}
async function save() {
  const f = form.value
  if (!f.name && f.domains[0]) f.name = f.domains[0].replace(/[^a-z0-9]+/g, '-').replace(/^-+|-+$/g, '').slice(0, 24)
  drawer.value = false
  const ok = await task(() => put(`/sites/${f.name}`, f), t('sites.saved'))
  if (!ok) drawer.value = true
  load()
}
const types = computed(() => [
  { v: 'proxy', icon: ArrowRightLeft, title: t('sites.type.proxy'), desc: t('sites.type.proxyDesc') },
  { v: 'static', icon: FolderTree, title: t('sites.type.static'), desc: t('sites.type.staticDesc') },
  { v: 'php', icon: FileCode2, title: 'PHP', desc: t('sites.type.phpDesc') },
])

// --- actions ------------------------------------------------------------------
async function issueCert(s: SiteItem) {
  await task(() => post(`/sites/${s.spec.name}/cert`), t('sites.certIssued'))
  load()
}
const delSite = ref<SiteItem | null>(null)
const purge = ref(false)
async function remove() {
  const s = delSite.value!
  delSite.value = null
  await run(() => del(`/sites/${s.spec.name}?purge=${purge.value ? 1 : 0}`), t('sites.deleted'))
  load()
}
const logs = ref<{ open: boolean; name: string; access: string[]; error: string[] }>({ open: false, name: '', access: [], error: [] })
async function showLogs(s: SiteItem) {
  const r = await run(() => get<{ access: string; error: string }>(`/sites/${s.spec.name}/logs?lines=300`))
  if (r) logs.value = { open: true, name: s.spec.name, access: r.access.split('\n'), error: r.error.split('\n') }
}
function onMenu(key: string, s: SiteItem) {
  if (key === 'edit') openEdit(s)
  else if (key === 'cert') issueCert(s)
  else if (key === 'logs') showLogs(s)
  else if (key === 'files') router.push({ path: '/files', query: { path: siteDir(s) } })
  else if (key === 'delete') {
    purge.value = false
    delSite.value = s
  }
}

function certState(s: SiteItem) {
  if (!s.spec.ssl) return { state: 'inactive', label: t('sites.noSsl') }
  if (!s.cert) return { state: 'pending', label: t('sites.certPending') }
  const days = Math.round((toMs(s.cert.not_after) - Date.now()) / 86400000)
  if (days < 0) return { state: 'expired', label: t('sites.certExpired') }
  return { state: days < 14 ? 'expiring' : 'valid', label: t('sites.certDays', { n: days }) }
}

const cols = computed<DataTableColumns<SiteItem>>(() => [
  {
    title: t('sites.domain'), key: 'domains',
    render: (s) => h('div', { class: 'row', style: 'gap:12px' }, [
      h('div', { class: 'icon-tile', style: 'width:34px;height:34px' }, h(s.spec.ssl && s.cert ? Lock : LockOpen, { size: 16 })),
      h('div', { style: 'min-width:0' }, [
        h('a', { href: `${s.spec.ssl ? 'https' : 'http'}://${s.spec.domains[0]}`, target: '_blank', rel: 'noopener', class: 'site-link' }, [s.spec.domains[0], h(ExternalLink, { size: 12 })]),
        h('div', { class: 'muted small truncate' }, s.spec.domains.slice(1).join(', ') || s.spec.name),
      ]),
    ]),
  },
  { title: t('sites.typeLabel'), key: 'type', width: 130, render: (s) => h(NTag, { size: 'small', bordered: false }, () => (s.spec.type === 'php' ? `PHP ${s.spec.php_version}` : t('sites.type.' + s.spec.type))) },
  { title: t('sites.target'), key: 'target', ellipsis: { tooltip: true }, render: (s) => h('span', { class: 'mono small' }, s.spec.type === 'proxy' ? s.spec.upstream : siteDir(s)) },
  { title: 'SSL', key: 'ssl', width: 170, render: (s) => h(StatusBadge, certState(s)) },
  {
    title: '', key: 'actions', width: 60,
    render: (s) => h(NDropdown, {
      trigger: 'click', placement: 'bottom-end',
      options: [
        { key: 'edit', label: t('common.edit') },
        { key: 'cert', label: t('sites.issueCert'), disabled: !s.spec.ssl },
        { key: 'logs', label: t('sites.logs') },
        { key: 'files', label: t('sites.openFiles'), disabled: s.spec.type === 'proxy' },
        { type: 'divider', key: 'd' },
        { key: 'delete', label: t('common.delete'), props: { style: 'color:#ef4444' } },
      ],
      onSelect: (k: string) => onMenu(k, s),
    }, () => h(NButton, { quaternary: true, size: 'small' }, () => h(MoreHorizontal, { size: 16 }))),
  },
])
</script>

<template>
  <div class="page">
    <PageHeader :title="t('nav.sites')" :subtitle="t('sites.subtitle')" :icon="Globe">
      <template #meta>
        <div v-if="web?.installed" class="row small" style="margin-top: 6px"><span class="muted">{{ web.server }}</span><StatusBadge :state="web.running ? 'running' : 'stopped'" /></div>
      </template>
      <n-button v-if="web?.installed" type="primary" @click="openEdit()"><Plus :size="16" style="margin-right: 6px" />{{ t('sites.new') }}</n-button>
    </PageHeader>

    <n-card v-if="web && !web.installed">
      <EmptyState :icon="Globe" :title="t('sites.webTitle')" :description="t('sites.webDesc')">
        <div class="grid grid-2" style="width: 100%; max-width: 560px; text-align: left">
          <div v-for="w in ['nginx', 'apache']" :key="w" class="choice" @click="task(() => post(`/software/${w}/install`), t('store.installed', { n: w })).then(load)">
            <div class="row"><RuntimeBadge :name="w" :size="36" /><b>{{ w === 'nginx' ? 'Nginx' : 'Apache' }}</b></div>
            <div class="muted small" style="margin: 10px 0 12px">{{ t('store.desc.' + w) }}</div>
            <n-button type="primary" size="small" block>{{ t('common.install') }}</n-button>
          </div>
        </div>
      </EmptyState>
    </n-card>
    <n-card v-else-if="web && !sites.length">
      <EmptyState :icon="Globe" :title="t('sites.emptyTitle')" :description="t('sites.emptyDesc')">
        <n-button type="primary" @click="openEdit()"><Plus :size="16" style="margin-right: 6px" />{{ t('sites.new') }}</n-button>
      </EmptyState>
    </n-card>
    <n-card v-else-if="web" content-style="padding: 0">
      <n-data-table :columns="cols" :data="sites" :bordered="false" :row-key="(s: SiteItem) => s.spec.name" />
    </n-card>

    <n-drawer v-model:show="drawer" :width="560">
      <n-drawer-content :title="editing ? form.domains[0] : t('sites.new')" closable>
        <n-form label-placement="top" :show-feedback="false" class="stack" style="gap: 18px">
          <n-form-item :label="t('sites.domains')">
            <n-dynamic-tags v-model:value="form.domains" />
          </n-form-item>
          <div class="muted small" style="margin-top: -10px">{{ t('sites.domainsHint') }}</div>
          <n-form-item :label="t('sites.typeLabel')">
            <div class="grid grid-3" style="width: 100%; gap: 8px">
              <div v-for="x in types" :key="x.v" class="choice" :class="{ active: form.type === x.v }" @click="form.type = x.v as SiteSpec['type']">
                <component :is="x.icon" :size="18" />
                <div style="font-weight: 600; margin-top: 6px">{{ x.title }}</div>
                <div class="muted small">{{ x.desc }}</div>
              </div>
            </div>
          </n-form-item>
          <n-form-item v-if="form.type === 'proxy'" :label="t('sites.upstream')">
            <n-input v-model:value="form.upstream" placeholder="127.0.0.1:3000" class="mono" />
          </n-form-item>
          <template v-else>
            <n-form-item :label="t('sites.root')">
              <n-input v-model:value="form.root" placeholder="public_html" class="mono"><template #prefix><span class="muted">/srv/www/{{ editing ? '…' : form.domains[0] || 'example.com' }}/</span></template></n-input>
            </n-form-item>
            <n-form-item v-if="form.type === 'php'" :label="t('sites.phpVersion')">
              <n-select v-model:value="form.php_version" :options="phpVersions.map((v) => ({ label: 'PHP ' + v, value: v }))" />
            </n-form-item>
            <n-alert v-if="form.type === 'php' && !phpVersions.length" type="warning" :show-icon="false">{{ t('sites.noPhp') }}</n-alert>
          </template>
          <n-form-item v-if="!editing" :label="t('sites.name')">
            <n-input v-model:value="form.name" :placeholder="t('sites.nameAuto')" class="mono" />
          </n-form-item>
          <div class="row-between">
            <div><b>{{ t('sites.ssl') }}</b><div class="muted small">{{ t('sites.sslHint') }}</div></div>
            <n-switch v-model:value="form.ssl" />
          </div>
          <div v-if="form.ssl" class="row-between">
            <div><b>{{ t('sites.forceHttps') }}</b></div>
            <n-switch v-model:value="form.force_https" />
          </div>
          <n-form-item :label="t('sites.maxBody')">
            <n-input-number v-model:value="form.max_body_mb" :min="1" :max="10240"><template #suffix>MB</template></n-input-number>
          </n-form-item>
        </n-form>
        <template #footer>
          <div class="row">
            <n-button @click="drawer = false">{{ t('common.cancel') }}</n-button>
            <n-button type="primary" :disabled="!form.domains.length" @click="save">{{ t('common.save') }}</n-button>
          </div>
        </template>
      </n-drawer-content>
    </n-drawer>

    <n-modal :show="!!delSite" preset="card" :title="t('sites.deleteTitle')" style="max-width: 440px" :bordered="false" @update:show="(v: boolean) => !v && (delSite = null)">
      <p>{{ t('sites.deleteConfirm', { d: delSite?.spec.domains[0] ?? '' }) }}</p>
      <n-checkbox v-if="delSite?.spec.type !== 'proxy'" v-model:checked="purge">{{ t('sites.purge') }}</n-checkbox>
      <template #footer><n-button type="error" block @click="remove">{{ t('common.delete') }}</n-button></template>
    </n-modal>

    <n-modal v-model:show="logs.open" preset="card" :title="logs.name" style="max-width: 1000px" :bordered="false">
      <n-tabs type="segment">
        <n-tab-pane name="access" :tab="t('sites.accessLog')"><LogViewer :lines="logs.access" height="60vh" /></n-tab-pane>
        <n-tab-pane name="error" :tab="t('sites.errorLog')"><LogViewer :lines="logs.error" height="60vh" /></n-tab-pane>
      </n-tabs>
    </n-modal>
  </div>
</template>

<style scoped>
:deep(.site-link) {
  font-weight: 600;
  color: inherit;
  text-decoration: none;
  display: inline-flex;
  align-items: center;
  gap: 6px;
}
:deep(.site-link:hover) {
  color: var(--brand-a);
}
</style>
