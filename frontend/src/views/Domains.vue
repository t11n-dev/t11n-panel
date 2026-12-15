<script setup lang="ts">
import { computed, h, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { NButton, NCard, NDataTable, NTag, NAlert } from 'naive-ui'
import type { DataTableColumns } from 'naive-ui'
import { Link2, Plus, RefreshCw } from 'lucide-vue-next'
import PageHeader from '../components/PageHeader.vue'
import EmptyState from '../components/EmptyState.vue'
import StatusBadge from '../components/StatusBadge.vue'
import { get, q } from '../api'
import type { SiteItem } from '../types'
import { t } from '../i18n'

interface Check { ips: string[]; server_ip: string; ok: boolean }
interface Row { domain: string; uses: string[]; dir: string }

const router = useRouter()
const rows = ref<Row[] | null>(null)
const checks = ref<Record<string, Check | undefined>>({})
const ip = computed(() => Object.values(checks.value).find((c) => c?.server_ip)?.server_ip ?? '…')

async function load() {
  const [s, m] = await Promise.all([
    get<{ sites: SiteItem[] }>('/sites').catch(() => ({ sites: [] as SiteItem[] })),
    get<{ installed: boolean; domains?: { name: string }[] }>('/mail').catch(() => null),
  ])
  const map = new Map<string, Row>()
  for (const x of s.sites) for (const d of x.spec.domains) map.set(d, { domain: d, uses: ['website'], dir: x.dir ?? '' })
  for (const d of m?.domains ?? []) {
    const r = map.get(d.name)
    if (r) r.uses.push('mail')
    else map.set(d.name, { domain: d.name, uses: ['mail'], dir: '' })
  }
  rows.value = [...map.values()].sort((a, b) => a.domain.localeCompare(b.domain))
  check()
}
async function check() {
  checks.value = {}
  await Promise.all((rows.value ?? []).map(async (r) => {
    const c = await get<Check>('/domains/check' + q({ domain: r.domain })).catch(() => ({ ips: [], server_ip: '', ok: false }))
    checks.value = { ...checks.value, [r.domain]: c }
  }))
}
onMounted(load)

function dns(r: Row) {
  const c = checks.value[r.domain]
  if (!c) return { state: 'pending', label: t('dom.checking') }
  if (c.ok) return { state: 'valid', label: t('dom.ok') }
  return c.ips.length ? { state: 'expiring', label: t('dom.notHere', { ip: c.ips[0]! }) } : { state: 'missing', label: t('dom.none') }
}
const cols = computed<DataTableColumns<Row>>(() => [
  { title: t('sites.domain'), key: 'domain', render: (r) => h('b', r.domain) },
  { title: t('dom.usedBy'), key: 'uses', width: 180, render: (r) => h('div', { class: 'row', style: 'gap:6px' }, r.uses.map((u) =>
    h(NTag, { size: 'small', bordered: false, style: 'cursor:pointer', onClick: () => router.push(u === 'mail' ? '/mail' : '/sites') }, () => t('dom.' + u)))) },
  { title: t('dom.folder'), key: 'dir', render: (r) => r.dir ? h('a', { class: 'mono small', style: 'cursor:pointer;color:var(--brand-a)', onClick: () => router.push({ path: '/files', query: { path: r.dir } }) }, r.dir) : '—' },
  { title: t('dom.dns'), key: 'dns', width: 260, render: (r) => h(StatusBadge, dns(r)) },
])
const add = () => router.push({ path: '/sites', query: { new: 1 } })
</script>

<template>
  <div class="page">
    <PageHeader :title="t('nav.domains')" :subtitle="t('dom.subtitle')" :icon="Link2">
      <n-button v-if="rows?.length" secondary @click="check"><RefreshCw :size="15" style="margin-right: 6px" />{{ t('dom.recheck') }}</n-button>
      <n-button type="primary" @click="add"><Plus :size="16" style="margin-right: 6px" />{{ t('dom.add') }}</n-button>
    </PageHeader>
    <n-card v-if="rows && !rows.length"><EmptyState :icon="Link2" :title="t('dom.empty')" :description="t('dom.emptyDesc')" /></n-card>
    <template v-else-if="rows">
      <n-alert type="info" :show-icon="false" style="margin-bottom: 16px">{{ t('dom.hint', { ip }) }}</n-alert>
      <n-card content-style="padding: 0"><n-data-table :columns="cols" :data="rows" :bordered="false" /></n-card>
    </template>
  </div>
</template>
