<script setup lang="ts">
import { computed } from 'vue'
import { t } from '../i18n'

const props = defineProps<{ state?: string; label?: string }>()

const kind = computed(() => {
  const s = (props.state ?? '').toLowerCase()
  if (['active', 'running', 'success', 'enabled', 'up', 'healthy', 'valid'].includes(s)) return 'ok'
  if (['activating', 'reloading', 'deactivating', 'restarting', 'partial', 'pending', 'expiring'].includes(s)) return 'warn'
  if (['failed', 'error', 'dead', 'exited', 'expired', 'missing'].includes(s)) return 'err'
  return 'off'
})
const text = computed(() => props.label ?? t(`state.${(props.state || 'unknown').toLowerCase()}`, {}, props.state || '—'))
</script>

<template>
  <span class="sb" :class="kind"><i />{{ text }}</span>
</template>

<style scoped>
.sb {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  font-size: 12.5px;
  font-weight: 550;
  padding: 3px 10px 3px 8px;
  border-radius: 999px;
  white-space: nowrap;
  background: color-mix(in srgb, currentColor 12%, transparent);
}
i {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: currentColor;
}
.ok {
  color: #10b981;
}
.ok i {
  box-shadow: 0 0 0 3px color-mix(in srgb, #10b981 25%, transparent);
  animation: pulse 2s infinite;
}
.warn {
  color: #f59e0b;
}
.err {
  color: #ef4444;
}
.off {
  color: var(--muted);
}
@keyframes pulse {
  50% {
    box-shadow: 0 0 0 5px color-mix(in srgb, #10b981 5%, transparent);
  }
}
</style>
