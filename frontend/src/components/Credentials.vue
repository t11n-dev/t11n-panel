<script setup lang="ts">
import { NModal } from 'naive-ui'
import CopyField from './CopyField.vue'
import { t } from '../i18n'
/** Shows generated login details once. */
defineProps<{ items: { label: string; value: string; secret?: boolean }[] | null }>()
const emit = defineEmits<{ close: [] }>()
</script>

<template>
  <n-modal :show="!!items" preset="card" :title="t('users.credentials')" style="max-width: 500px" :bordered="false" :mask-closable="false" @update:show="(v: boolean) => !v && emit('close')">
    <p class="muted small" style="margin-top: 0">{{ t('users.credHint') }}</p>
    <div class="stack">
      <div v-for="x in items ?? []" :key="x.label"><div class="label" style="margin-bottom: 4px">{{ x.label }}</div><CopyField :value="x.value" :secret="x.secret" /></div>
    </div>
  </n-modal>
</template>
