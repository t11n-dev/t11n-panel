<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { NCard, NProgress, NDataTable, NButton, NSkeleton } from 'naive-ui'
import type { DataTableColumns } from 'naive-ui'
import { Cpu, MemoryStick, HardDrive, Network, Rocket, Globe, Database, Container, Clock, Server, RefreshCw, Store } from 'lucide-vue-next'
import AreaChart from '../components/AreaChart.vue'
import { get, formatBytes, formatDuration } from '../api'
import { t } from '../i18n'
import { session } from '../session'

interface Usage { total: number; used: number; percent: number }
interface Stats { cpu_percent: number; load: number[]; mem: Usage; swap: Usage; disk: Usage; uptime: number }
interface Point { t: number; cpu: number; mem: number; rx: number; tx: number; rd: number; wr: number }
interface Info { hostname: string; platform: string; platform_version: string; kernel: string; arch: string; cpu_model: string; cpu_cores: number }
interface Proc { pid: number; name: string; user: string; cpu: number; mem: number; rss: number }
interface Overview { apps: { total: number; running: number }; sites: number; cron: number; docker: { installed: boolean; running: boolean }; databases: { name: string; title: string; installed: boolean; running: boolean }[] }

const router = useRouter()
const info = ref<Info>()
const stats = ref<Stats>()
const hist = ref<Point[]>([])
const procs = ref<Proc[]>([])
const ov = ref<Overview>()
const fresh = ref(false)
get<{ installed: boolean; category: string }[]>('/software')
  .then((l) => (fresh.value = !l.some((x) => x.installed && ['web', 'database', 'mail'].includes(x.category))))
  .catch(() => {})
let timer: number | undefined

async function poll() {
  const r = await get<{ stats: Stats; history: Point[] }>('/system/stats').catch(() => null)
  if (r) {
    stats.value = r.stats
    hist.value = r.history
  }
}
async function loadProcs() {
  procs.value = (await get<Proc[]>('/system/processes').catch(() => [])).slice(0, 8)
}

onMounted(async () => {
  get<Info>('/system/info').then((i) => (info.value = i)).catch(() => {})
  get<Overview>('/overview').then((o) => (ov.value = o)).catch(() => {})
  loadProcs()
  await poll()
  timer = window.setInterval(() => document.visibilityState === 'visible' && poll(), 2000)
})
onUnmounted(() => clearInterval(timer))

const last = computed(() => hist.value[hist.value.length - 1])
const kpis = computed(() => [
  { key: 'cpu', icon: Cpu, label: t('dash.cpu'), pct: stats.value?.cpu_percent ?? 0, sub: `${t('dash.load')} ${stats.value?.load?.map((l) => l.toFixed(2)).join(' · ') ?? '—'}`, color: '#6366F1' },
  { key: 'mem', icon: MemoryStick, label: t('dash.memory'), pct: stats.value?.mem.percent ?? 0, sub: `${formatBytes(stats.value?.mem.used)} / ${formatBytes(stats.value?.mem.total)}`, color: '#06B6D4' },
  { key: 'disk', icon: HardDrive, label: t('dash.disk'), pct: stats.value?.disk.percent ?? 0, sub: `${formatBytes(stats.value?.disk.used)} / ${formatBytes(stats.value?.disk.total)}`, color: '#10B981' },
  { key: 'swap', icon: Server, label: 'Swap', pct: stats.value?.swap.percent ?? 0, sub: stats.value?.swap.total ? `${formatBytes(stats.value?.swap.used)} / ${formatBytes(stats.value?.swap.total)}` : t('dash.noSwap'), color: '#F59E0B' },
])
const barColor = (p: number, c: string) => (p > 90 ? '#EF4444' : p > 75 ? '#F59E0B' : c)

const tiles = computed(() => [
  { icon: Rocket, label: t('nav.apps'), value: ov.value ? `${ov.value.apps.running}/${ov.value.apps.total}` : '—', sub: t('dash.running'), to: '/apps' },
  { icon: Globe, label: t('nav.sites'), value: ov.value?.sites ?? '—', sub: t('dash.configured'), to: '/sites' },
  { icon: Database, label: t('nav.databases'), value: ov.value ? ov.value.databases.filter((d) => d.running).length : '—', sub: t('dash.enginesRunning'), to: '/databases' },
  { icon: Container, label: 'Docker', value: ov.value ? (ov.value.docker.running ? t('state.running') : ov.value.docker.installed ? t('state.stopped') : t('dash.notInstalled')) : '—', sub: ' ', to: '/docker' },
  { icon: Clock, label: t('nav.cron'), value: ov.value?.cron ?? '—', sub: t('dash.jobs'), to: '/cron' },
])

const procCols = computed<DataTableColumns<Proc>>(() => [
  { title: 'PID', key: 'pid', width: 80 },
  { title: t('common.name'), key: 'name', ellipsis: { tooltip: true } },
  { title: t('common.user'), key: 'user', width: 110, ellipsis: true },
  { title: 'CPU', key: 'cpu', width: 80, render: (r) => r.cpu.toFixed(1) + '%' },
  { title: 'RAM', key: 'rss', width: 100, render: (r) => formatBytes(r.rss) },
])

const greeting = computed(() => {
  const h = new Date().getHours()
  return t(h < 12 ? 'dash.morning' : h < 18 ? 'dash.afternoon' : 'dash.evening', { name: session.user ?? '' })
})
</script>

<template>
  <div class="page">
    <div class="hero-row">
      <div>
        <h1 class="greet">{{ greeting }}</h1>
        <p class="muted" v-if="info">
          <b>{{ info.hostname }}</b> · {{ info.platform }} {{ info.platform_version }} · {{ info.arch }} · {{ t('dash.uptime') }}
          {{ formatDuration(stats?.uptime ?? 0) }}
        </p>
        <n-skeleton v-else text width="320px" />
      </div>
    </div>

    <n-card v-if="fresh" class="hover-card" style="margin-bottom: 16px" @click="router.push('/store')">
      <div class="row">
        <div class="icon-tile"><Store :size="19" /></div>
        <div class="grow"><b>{{ t('store.freshTitle') }}</b><div class="muted small">{{ t('store.freshDesc') }}</div></div>
        <n-button type="primary">{{ t('store.freshButton') }}</n-button>
      </div>
    </n-card>

    <div class="grid grid-4">
      <n-card v-for="k in kpis" :key="k.key" class="kpi">
        <div class="row-between">
          <div class="row">
            <div class="icon-tile" :style="{ background: k.color + '22', color: k.color }"><component :is="k.icon" :size="19" /></div>
            <div>
              <div class="label">{{ k.label }}</div>
              <div class="big">{{ k.pct.toFixed(k.key === 'cpu' ? 1 : 0) }}<small>%</small></div>
            </div>
          </div>
        </div>
        <n-progress type="line" :percentage="Math.min(100, k.pct)" :show-indicator="false" :color="barColor(k.pct, k.color)" :height="6" style="margin: 14px 0 8px" />
        <div class="muted small truncate">{{ k.sub }}</div>
      </n-card>
    </div>

    <div class="grid grid-2" style="margin-top: 16px">
      <n-card>
        <div class="row-between chart-head">
          <div class="row"><Cpu :size="17" /><b>{{ t('dash.cpuMem') }}</b></div>
          <div class="legend"><span><i style="background: #6366f1" />CPU</span><span><i style="background: #06b6d4" />RAM</span></div>
        </div>
        <AreaChart :series="[{ values: hist.map((p) => p.cpu), color: '#6366F1' }, { values: hist.map((p) => p.mem), color: '#06B6D4' }]" :max="100" :height="170" />
      </n-card>
      <n-card>
        <div class="row-between chart-head">
          <div class="row"><Network :size="17" /><b>{{ t('dash.network') }}</b></div>
          <div class="legend">
            <span><i style="background: #10b981" />↓ {{ formatBytes(last?.rx) }}/s</span>
            <span><i style="background: #f59e0b" />↑ {{ formatBytes(last?.tx) }}/s</span>
          </div>
        </div>
        <AreaChart :series="[{ values: hist.map((p) => p.rx), color: '#10B981' }, { values: hist.map((p) => p.tx), color: '#F59E0B' }]" :height="170" />
      </n-card>
    </div>

    <div class="tiles">
      <n-card v-for="x in tiles" :key="x.to" class="hover-card" size="small" @click="router.push(x.to)">
        <div class="row">
          <div class="icon-tile"><component :is="x.icon" :size="18" /></div>
          <div class="grow">
            <div class="label">{{ x.label }}</div>
            <div class="tile-val">{{ x.value }} <span class="muted small">{{ x.sub }}</span></div>
          </div>
        </div>
      </n-card>
    </div>

    <div class="grid grid-2" style="margin-top: 16px">
      <n-card :title="t('dash.system')">
        <div v-if="info" class="kv">
          <span>{{ t('dash.hostname') }}</span><b>{{ info.hostname }}</b>
          <span>OS</span><b>{{ info.platform }} {{ info.platform_version }}</b>
          <span>Kernel</span><b class="mono">{{ info.kernel }}</b>
          <span>CPU</span><b>{{ info.cpu_model || '—' }} × {{ info.cpu_cores }}</b>
          <span>{{ t('dash.disk') }} I/O</span><b>R {{ formatBytes(last?.rd) }}/s · W {{ formatBytes(last?.wr) }}/s</b>
          <span>{{ t('dash.uptime') }}</span><b>{{ formatDuration(stats?.uptime ?? 0) }}</b>
        </div>
      </n-card>
      <n-card :title="t('dash.topProcesses')">
        <template #header-extra>
          <n-button quaternary size="small" @click="loadProcs"><RefreshCw :size="15" /></n-button>
        </template>
        <n-data-table :columns="procCols" :data="procs" size="small" :bordered="false" />
      </n-card>
    </div>
  </div>
</template>

<style scoped>
.hero-row {
  margin-bottom: 20px;
}
.greet {
  margin: 0 0 4px;
  font-size: 24px;
  letter-spacing: -0.02em;
}
.hero-row p {
  margin: 0;
  font-size: 13.5px;
}
.big {
  font-size: 26px;
  font-weight: 700;
  letter-spacing: -0.02em;
  line-height: 1.1;
}
.big small {
  font-size: 15px;
  color: var(--muted);
  margin-left: 2px;
}
.chart-head {
  margin-bottom: 12px;
}
.legend {
  display: flex;
  gap: 14px;
  font-size: 12.5px;
  color: var(--muted);
}
.legend i {
  display: inline-block;
  width: 9px;
  height: 9px;
  border-radius: 3px;
  margin-right: 6px;
}
.tiles {
  display: grid;
  gap: 16px;
  margin-top: 16px;
  grid-template-columns: repeat(auto-fit, minmax(190px, 1fr));
}
.tile-val {
  font-size: 18px;
  font-weight: 700;
}
.kv {
  display: grid;
  grid-template-columns: 130px 1fr;
  gap: 10px 16px;
  font-size: 13.5px;
}
.kv span {
  color: var(--muted);
}
.kv b {
  font-weight: 550;
  overflow-wrap: anywhere;
}
</style>
