<script setup lang="ts">
import { nextTick, onMounted, onUnmounted, ref } from 'vue'
import {
  NCard, NTabs, NTabPane, NTable, NButton, NSelect, NSpace, NTag, NAlert, NModal, NEmpty, NSpin,
  useDialog, useMessage,
} from 'naive-ui'
import { api } from '../api'
import type { RuntimeInfo, RuntimeVersion, Task } from '../api'
import { t } from '../i18n'

const message = useMessage()
const dialog = useDialog()

const providers = ref<RuntimeInfo[]>([])
const current = ref('')
const installed = ref<RuntimeVersion[]>([])
const remote = ref<string[]>([])
const selected = ref<string | null>(null)
const loading = ref(false)
const error = ref('')

// install/uninstall log modal
const showLog = ref(false)
const logTitle = ref('')
const logLines = ref<string[]>([])
const logStatus = ref<Task['status']>('running')
const logBox = ref<HTMLElement>()
let es: EventSource | null = null

async function loadProviders() {
  try {
    providers.value = await api<RuntimeInfo[]>('/runtimes')
    if (!current.value && providers.value.length) await select(providers.value[0]!.name)
  } catch (e) {
    error.value = (e as Error).message
  }
}

async function select(name: string) {
  current.value = name
  installed.value = []
  remote.value = []
  selected.value = null
  error.value = ''
  const p = providers.value.find((x) => x.name === name)
  if (!p?.available) return
  loading.value = true
  try {
    const [i, r] = await Promise.all([
      api<RuntimeVersion[] | null>(`/runtimes/${name}/installed`),
      api<string[] | null>(`/runtimes/${name}/remote`),
    ])
    installed.value = i ?? []
    remote.value = r ?? []
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    loading.value = false
  }
}

function follow(task: Task) {
  es?.close()
  logTitle.value = task.title
  logLines.value = []
  logStatus.value = 'running'
  showLog.value = true
  es = new EventSource(`/api/tasks/${task.id}/events`)
  es.addEventListener('log', (ev) => {
    logLines.value.push(JSON.parse((ev as MessageEvent).data))
    nextTick(() => logBox.value?.scrollTo({ top: logBox.value.scrollHeight }))
  })
  es.addEventListener('done', (ev) => {
    const t = JSON.parse((ev as MessageEvent).data) as Task
    logStatus.value = t.status
    if (t.status === 'failed') logLines.value.push('✗ ' + (t.error ?? 'failed'))
    es?.close()
    select(current.value)
  })
}

async function run(action: 'install' | 'uninstall', version: string) {
  try {
    const task = await api<Task>(`/runtimes/${current.value}/${action}`, { method: 'POST', body: { version } })
    follow(task)
  } catch (e) {
    message.error((e as Error).message)
  }
}

function confirmUninstall(v: string) {
  dialog.warning({
    title: t('rt.confirmTitle'),
    content: t('rt.confirmBody', { name: current.value, version: v }),
    positiveText: t('rt.remove'),
    negativeText: t('common.cancel'),
    onPositiveClick: () => run('uninstall', v),
  })
}

onMounted(loadProviders)
onUnmounted(() => es?.close())
</script>

<template>
  <n-card title="Runtimes">
    <n-tabs type="line" :value="current" @update:value="select">
      <n-tab-pane v-for="p in providers" :key="p.name" :name="p.name" :tab="p.title">
        <n-alert v-if="!p.available" type="warning" :title="t('rt.notReady', { name: p.title })">
          {{ p.hint }}
        </n-alert>
        <template v-else>
          <n-space align="center" style="margin-bottom: 16px">
            <n-select
              v-model:value="selected"
              filterable
              tag
              :placeholder="t('rt.pickVersion')"
              :options="remote.map((v) => ({ label: v, value: v }))"
              style="width: 260px"
            />
            <n-button type="primary" :disabled="!selected" @click="run('install', selected!)">{{ t('rt.install') }}</n-button>
            <n-tag size="small" :bordered="false">{{ p.backend }}</n-tag>
          </n-space>
          <n-alert v-if="error" type="error" style="margin-bottom: 12px">{{ error }}</n-alert>
          <n-spin :show="loading">
            <n-table v-if="installed.length" size="small" :single-line="false">
              <thead>
                <tr>
                  <th>{{ t('rt.version') }}</th>
                  <th>{{ t('rt.path') }}</th>
                  <th style="width: 100px"></th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="v in installed" :key="v.version">
                  <td>{{ v.version }}</td>
                  <td><code>{{ v.path }}</code></td>
                  <td>
                    <n-button size="small" tertiary type="error" @click="confirmUninstall(v.version)">{{ t('rt.remove') }}</n-button>
                  </td>
                </tr>
              </tbody>
            </n-table>
            <n-empty v-else :description="t('rt.empty')" />
          </n-spin>
        </template>
      </n-tab-pane>
    </n-tabs>
  </n-card>

  <n-modal v-model:show="showLog" preset="card" :title="logTitle" style="max-width: 860px">
    <pre ref="logBox" class="log">{{ logLines.join('\n') }}</pre>
    <template #footer>
      <n-tag :type="logStatus === 'success' ? 'success' : logStatus === 'failed' ? 'error' : 'info'">
        {{ logStatus }}
      </n-tag>
    </template>
  </n-modal>
</template>

<style scoped>
.log {
  background: #0d1117;
  color: #c9d1d9;
  padding: 12px;
  border-radius: 6px;
  height: 420px;
  overflow: auto;
  font-size: 12px;
  margin: 0;
  white-space: pre-wrap;
  word-break: break-all;
}
</style>
