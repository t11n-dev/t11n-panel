<script setup lang="ts">
import { computed } from 'vue'
import { NModal, NButton, NSpin } from 'naive-ui'
import { CircleCheck, CircleX } from 'lucide-vue-next'
import LogViewer from './LogViewer.vue'
import { taskState } from '../tasks'
import { t } from '../i18n'

const status = computed(() => taskState.task?.status ?? 'running')
</script>

<template>
  <n-modal v-model:show="taskState.open" preset="card" style="max-width: 900px; width: calc(100vw - 32px)" :bordered="false">
    <template #header>
      <div class="row">
        <n-spin v-if="status === 'running'" :size="18" />
        <CircleCheck v-else-if="status === 'success'" :size="20" color="#10b981" />
        <CircleX v-else :size="20" color="#ef4444" />
        <span>{{ taskState.task?.title }}</span>
      </div>
    </template>
    <LogViewer :lines="taskState.lines" height="min(60vh, 520px)">
      <div v-if="status === 'failed' && taskState.task?.error" class="fail">✗ {{ taskState.task.error }}</div>
    </LogViewer>
    <template #footer>
      <div class="row-between">
        <span class="muted small">
          {{ status === 'running' ? t('task.running') : status === 'success' ? t('task.success') : t('task.failed') }}
        </span>
        <n-button @click="taskState.open = false">{{ status === 'running' ? t('task.background') : t('common.close') }}</n-button>
      </div>
    </template>
  </n-modal>
</template>

<style scoped>
.fail {
  color: #f87171;
  margin-top: 6px;
  font-weight: 600;
}
</style>
