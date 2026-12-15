<script setup lang="ts">
import { NInput, NButton } from 'naive-ui'
import { Plus, Trash2 } from 'lucide-vue-next'
import { t } from '../i18n'

const model = defineModel<{ key: string; value: string }[]>({ required: true })
function add() {
  model.value = [...model.value, { key: '', value: '' }]
}
function remove(i: number) {
  model.value = model.value.filter((_, j) => j !== i)
}
function paste(e: ClipboardEvent, i: number) {
  const text = e.clipboardData?.getData('text') ?? ''
  if (!text.includes('\n') || !text.includes('=')) return
  e.preventDefault()
  const rows = text
    .split('\n')
    .map((l) => l.trim())
    .filter((l) => l && !l.startsWith('#') && l.includes('='))
    .map((l) => {
      const k = l.slice(0, l.indexOf('=')).replace(/^export\s+/, '').trim()
      let v = l.slice(l.indexOf('=') + 1).trim()
      if ((v.startsWith('"') && v.endsWith('"')) || (v.startsWith("'") && v.endsWith("'"))) v = v.slice(1, -1)
      return { key: k, value: v }
    })
  const copy = [...model.value]
  copy.splice(i, 1, ...rows)
  model.value = copy
}
</script>

<template>
  <div class="stack" style="gap: 8px">
    <div v-for="(row, i) in model" :key="i" class="row" style="gap: 8px">
      <n-input v-model:value="row.key" placeholder="KEY" class="mono" style="max-width: 260px" @paste="paste($event, i)" />
      <n-input v-model:value="row.value" placeholder="value" class="mono" type="password" show-password-on="click" />
      <n-button quaternary @click="remove(i)"><Trash2 :size="16" /></n-button>
    </div>
    <div class="row">
      <n-button dashed size="small" @click="add"><Plus :size="15" style="margin-right: 6px" />{{ t('env.add') }}</n-button>
      <span class="muted small">{{ t('env.pasteHint') }}</span>
    </div>
  </div>
</template>
