<script setup lang="ts">
import { ref } from 'vue'
import { NInput, NButton } from 'naive-ui'
import { Copy, Check, Eye, EyeOff } from 'lucide-vue-next'
import { copy } from '../api'

const props = defineProps<{ value: string; secret?: boolean }>()
const done = ref(false)
const shown = ref(!props.secret)
async function doCopy() {
  await copy(props.value)
  done.value = true
  setTimeout(() => (done.value = false), 1500)
}
</script>

<template>
  <div class="row" style="gap: 6px">
    <n-input :value="shown ? value : '••••••••••••••••'" readonly class="mono" />
    <n-button v-if="secret" quaternary @click="shown = !shown">
      <component :is="shown ? EyeOff : Eye" :size="16" />
    </n-button>
    <n-button secondary @click="doCopy">
      <component :is="done ? Check : Copy" :size="16" />
    </n-button>
  </div>
</template>
