<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue'
import { NGrid, NGi, NCard, NProgress, NDescriptions, NDescriptionsItem, NStatistic } from 'naive-ui'
import { api, formatBytes, formatDuration } from '../api'
import type { SysInfo, SysStats } from '../api'
import { t } from '../i18n'

const info = ref<SysInfo>()
const stats = ref<SysStats>()
const rate = ref({ rx: 0, tx: 0 })
let prev: { t: number; rx: number; tx: number } | null = null
let timer: number | undefined

async function poll() {
  try {
    const s = await api<SysStats>('/system/stats')
    const now = Date.now()
    if (prev) {
      const dt = (now - prev.t) / 1000
      rate.value = { rx: (s.net_rx - prev.rx) / dt, tx: (s.net_tx - prev.tx) / dt }
    }
    prev = { t: now, rx: s.net_rx, tx: s.net_tx }
    stats.value = s
  } catch {
    /* keep last values */
  }
}

onMounted(async () => {
  info.value = await api<SysInfo>('/system/info')
  await poll()
  timer = window.setInterval(poll, 3000)
})
onUnmounted(() => clearInterval(timer))

const pct = (n: number | undefined) => Math.round(n ?? 0)
</script>

<template>
  <n-grid cols="1 s:2 l:4" responsive="screen" :x-gap="16" :y-gap="16">
    <n-gi>
      <n-card title="CPU">
        <n-progress type="circle" :percentage="pct(stats?.cpu_percent)" />
        <div class="sub">{{ t('dash.load') }}: {{ stats?.load.map((l) => l.toFixed(2)).join(' / ') }}</div>
      </n-card>
    </n-gi>
    <n-gi>
      <n-card title="RAM">
        <n-progress type="circle" :percentage="pct(stats?.mem.percent)" />
        <div class="sub">{{ formatBytes(stats?.mem.used ?? 0) }} / {{ formatBytes(stats?.mem.total ?? 0) }}</div>
      </n-card>
    </n-gi>
    <n-gi>
      <n-card title="Disk /">
        <n-progress type="circle" :percentage="pct(stats?.disk.percent)" />
        <div class="sub">{{ formatBytes(stats?.disk.used ?? 0) }} / {{ formatBytes(stats?.disk.total ?? 0) }}</div>
      </n-card>
    </n-gi>
    <n-gi>
      <n-card title="Network">
        <n-statistic :label="t('dash.download')" :value="formatBytes(rate.rx) + '/s'" />
        <n-statistic :label="t('dash.upload')" :value="formatBytes(rate.tx) + '/s'" style="margin-top: 8px" />
      </n-card>
    </n-gi>
  </n-grid>

  <n-card :title="t('dash.system')" style="margin-top: 16px" v-if="info">
    <n-descriptions :column="2" label-placement="left">
      <n-descriptions-item label="Hostname">{{ info.hostname }}</n-descriptions-item>
      <n-descriptions-item label="OS">{{ info.platform }} {{ info.platform_version }}</n-descriptions-item>
      <n-descriptions-item label="Kernel">{{ info.kernel }} ({{ info.arch }})</n-descriptions-item>
      <n-descriptions-item label="CPU">{{ info.cpu_model }} × {{ info.cpu_cores }}</n-descriptions-item>
      <n-descriptions-item label="Uptime">{{ formatDuration(stats?.uptime ?? 0) }}</n-descriptions-item>
      <n-descriptions-item label="Swap">
        {{ formatBytes(stats?.swap.used ?? 0) }} / {{ formatBytes(stats?.swap.total ?? 0) }}
      </n-descriptions-item>
    </n-descriptions>
  </n-card>
</template>

<style scoped>
.sub {
  margin-top: 8px;
  opacity: 0.7;
  font-size: 13px;
}
</style>
