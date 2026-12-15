<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { NForm, NFormItem, NInput, NInputNumber, NSelect, NCollapseTransition, NAlert, NSwitch } from 'naive-ui'
import { GitBranch, Terminal as TermIcon } from 'lucide-vue-next'
import RuntimeBadge from './RuntimeBadge.vue'
import KeyValueEditor from './KeyValueEditor.vue'
import { get } from '../api'
import type { AppSpec, RtVersion } from '../types'
import { t } from '../i18n'

const props = defineProps<{ editing?: boolean; hideEnv?: boolean }>()
const spec = defineModel<AppSpec>({ required: true })

const installed = ref<Record<string, RtVersion[]>>({})
const source = ref<'git' | 'manual'>(spec.value.repo || !props.editing ? 'git' : 'manual')
const limits = ref(spec.value.memory_mb > 0 || spec.value.cpu_percent > 0)

onMounted(async () => {
  installed.value = await get<Record<string, RtVersion[]>>('/runtimes/installed').catch(() => ({}))
  pickVersion()
})

const runtimes = ['node', 'bun', 'deno', 'python', 'go', 'rust', 'php', 'none']
const versions = computed(() => (installed.value[spec.value.runtime] ?? []).map((v) => ({ label: v.version, value: v.version })))
function pickVersion() {
  if (spec.value.runtime === 'none') return (spec.value.version = '')
  const vs = versions.value
  if (!vs.some((v) => v.value === spec.value.version)) spec.value.version = vs[0]?.value ?? ''
}
watch(() => spec.value.runtime, pickVersion)

const presets: Record<string, { command: string; build: string; port: number }> = {
  node: { command: 'npm start', build: 'npm ci && npm run build --if-present', port: 3000 },
  bun: { command: 'bun run start', build: 'bun install', port: 3000 },
  deno: { command: 'deno task start', build: '', port: 8000 },
  python: { command: '.venv/bin/gunicorn -b 127.0.0.1:$PORT app:app', build: 'python -m venv .venv && .venv/bin/pip install -r requirements.txt', port: 8000 },
  go: { command: './app', build: 'go build -o app .', port: 8080 },
  rust: { command: './target/release/app', build: 'cargo build --release', port: 8080 },
  php: { command: 'php artisan serve --host=127.0.0.1 --port=$PORT', build: 'composer install --no-dev', port: 8000 },
  none: { command: './start.sh', build: '', port: 8080 },
}
function chooseRuntime(r: string) {
  const old = presets[spec.value.runtime]
  spec.value.runtime = r
  const p = presets[r]!
  if (!spec.value.command || spec.value.command === old?.command) spec.value.command = p.command
  if (!spec.value.build || spec.value.build === old?.build) spec.value.build = p.build
  if (!props.editing && (!spec.value.port || spec.value.port === old?.port)) spec.value.port = p.port
}
watch(source, (s) => {
  if (s === 'manual') spec.value.repo = ''
})
watch(limits, (on) => {
  if (!on) {
    spec.value.memory_mb = 0
    spec.value.cpu_percent = 0
  } else if (!spec.value.memory_mb) spec.value.memory_mb = 512
})
</script>

<template>
  <n-form label-placement="top" :show-feedback="false" class="stack" style="gap: 18px">
    <n-form-item :label="t('apps.name')">
      <n-input v-model:value="spec.name" :disabled="editing" placeholder="my-api" class="mono" />
    </n-form-item>

    <n-form-item :label="t('apps.runtime')">
      <div class="rt-grid">
        <div v-for="r in runtimes" :key="r" class="choice rt" :class="{ active: spec.runtime === r }" @click="chooseRuntime(r)">
          <RuntimeBadge :name="r" :size="30" />
          <span>{{ t('runtime.' + r, {}, r) }}</span>
        </div>
      </div>
    </n-form-item>

    <n-form-item v-if="spec.runtime !== 'none'" :label="t('apps.version')">
      <n-select v-model:value="spec.version" :options="versions" :placeholder="t('apps.noVersions')" />
    </n-form-item>
    <n-alert v-if="spec.runtime !== 'none' && !versions.length" type="warning" :show-icon="false">
      {{ t('apps.installRuntimeFirst') }} <router-link to="/runtimes">{{ t('nav.runtimes') }} →</router-link>
    </n-alert>

    <n-form-item :label="t('apps.source')">
      <div class="grid grid-2" style="width: 100%; gap: 10px">
        <div class="choice row" :class="{ active: source === 'git' }" @click="source = 'git'">
          <GitBranch :size="18" /><div><b>Git</b><div class="muted small">{{ t('apps.sourceGit') }}</div></div>
        </div>
        <div class="choice row" :class="{ active: source === 'manual' }" @click="source = 'manual'">
          <TermIcon :size="18" /><div><b>{{ t('apps.manual') }}</b><div class="muted small">{{ t('apps.sourceManual') }}</div></div>
        </div>
      </div>
    </n-form-item>

    <n-collapse-transition :show="source === 'git'">
      <div class="grid" style="grid-template-columns: 1fr 160px; gap: 12px">
        <n-form-item :label="t('apps.repo')">
          <n-input v-model:value="spec.repo" placeholder="https://github.com/you/app.git" class="mono" />
        </n-form-item>
        <n-form-item :label="t('apps.branch')">
          <n-input v-model:value="spec.branch" placeholder="main" class="mono" />
        </n-form-item>
      </div>
      <div class="muted small" style="margin-top: 6px">{{ t('apps.repoHint') }}</div>
    </n-collapse-transition>

    <n-form-item v-if="source === 'git'" :label="t('apps.build')">
      <n-input v-model:value="spec.build" class="mono" :placeholder="t('common.optional')" />
    </n-form-item>
    <div class="grid" style="grid-template-columns: 1fr 140px; gap: 12px">
      <n-form-item :label="t('apps.command')">
        <n-input v-model:value="spec.command" class="mono" />
      </n-form-item>
      <n-form-item :label="t('apps.port')">
        <n-input-number v-model:value="spec.port" :min="0" :max="65535" :show-button="false" />
      </n-form-item>
    </div>
    <div class="muted small" style="margin-top: -8px">{{ t('apps.portHint') }}</div>

    <div class="row-between">
      <div><b>{{ t('apps.limits') }}</b><div class="muted small">{{ t('apps.limitsHint') }}</div></div>
      <n-switch v-model:value="limits" />
    </div>
    <n-collapse-transition :show="limits">
      <div class="grid grid-2" style="gap: 12px">
        <n-form-item :label="t('apps.memory')">
          <n-input-number v-model:value="spec.memory_mb" :min="0" :step="128"><template #suffix>MB</template></n-input-number>
        </n-form-item>
        <n-form-item :label="t('apps.cpu')">
          <n-input-number v-model:value="spec.cpu_percent" :min="0" :max="6400" :step="25"><template #suffix>%</template></n-input-number>
        </n-form-item>
      </div>
    </n-collapse-transition>

    <n-form-item v-if="!hideEnv" :label="t('apps.env')">
      <KeyValueEditor v-model="spec.env" />
    </n-form-item>
  </n-form>
</template>

<style scoped>
.rt-grid {
  display: grid;
  grid-template-columns: repeat(4, 1fr);
  gap: 8px;
  width: 100%;
}
.rt {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 6px;
  padding: 12px 6px;
  font-size: 12.5px;
  font-weight: 550;
}
</style>
