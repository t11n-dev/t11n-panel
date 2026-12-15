<script setup lang="ts">
import { nextTick, ref, watch } from 'vue'

const props = withDefaults(defineProps<{ lines: string[]; height?: string; follow?: boolean }>(), {
  height: '420px',
  follow: true,
})
const box = ref<HTMLElement>()
const stick = ref(true)

function onScroll() {
  const el = box.value
  if (el) stick.value = el.scrollHeight - el.scrollTop - el.clientHeight < 40
}
watch(
  () => props.lines.length,
  () => {
    if (props.follow && stick.value) nextTick(() => box.value?.scrollTo({ top: box.value.scrollHeight }))
  },
  { immediate: true },
)
function cls(l: string) {
  if (l.startsWith('✓')) return 'ok'
  if (l.startsWith('✗') || /\b(error|fatal|failed)\b/i.test(l)) return 'err'
  if (l.startsWith('!') || /\bwarn(ing)?\b/i.test(l)) return 'warn'
  if (l.startsWith('▸')) return 'step'
  if (l.startsWith('$ ')) return 'cmd'
  return ''
}
</script>

<template>
  <div ref="box" class="log" :style="{ height }" @scroll="onScroll">
    <div v-for="(l, i) in lines" :key="i" :class="cls(l)">{{ l || ' ' }}</div>
    <slot />
  </div>
</template>

<style scoped>
.log {
  background: var(--code-bg);
  color: #c9d1d9;
  font-family: var(--mono);
  font-size: 12.5px;
  line-height: 1.6;
  padding: 14px 16px;
  border-radius: 12px;
  overflow: auto;
  white-space: pre-wrap;
  word-break: break-all;
  border: 1px solid var(--border);
}
.ok {
  color: #34d399;
}
.err {
  color: #f87171;
}
.warn {
  color: #fbbf24;
}
.step {
  color: #a5b4fc;
  font-weight: 600;
}
.cmd {
  color: #67e8f9;
}
</style>
