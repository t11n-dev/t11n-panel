<script setup lang="ts">
import { computed } from 'vue'
const props = withDefaults(defineProps<{ name?: string; size?: number }>(), { size: 40 })

// Brand-ish colors and monograms; no external logos are bundled.
const map: Record<string, { bg: string; fg: string; label: string }> = {
  node: { bg: '#3c873a', fg: '#fff', label: 'JS' },
  python: { bg: '#3572A5', fg: '#ffd43b', label: 'Py' },
  go: { bg: '#00ADD8', fg: '#fff', label: 'Go' },
  rust: { bg: '#B7410E', fg: '#fff', label: 'Rs' },
  php: { bg: '#777BB4', fg: '#fff', label: 'php' },
  bun: { bg: '#f9f1e1', fg: '#14151a', label: 'Bun' },
  deno: { bg: '#111', fg: '#fff', label: 'Deno' },
  none: { bg: '#334155', fg: '#e2e8f0', label: 'bin' },
  docker: { bg: '#1d63ed', fg: '#fff', label: 'Dk' },
  mariadb: { bg: '#003545', fg: '#c49a6c', label: 'Ma' },
  postgresql: { bg: '#336791', fg: '#fff', label: 'Pg' },
  redis: { bg: '#d82c20', fg: '#fff', label: 'Rd' },
  apache: { bg: '#c92037', fg: '#fff', label: 'Ap' },
  phpmyadmin: { bg: '#f89c0e', fg: '#2b3a67', label: 'pMA' },
  mail: { bg: '#7c3aed', fg: '#fff', label: '@' },
  ftp: { bg: '#0e7490', fg: '#fff', label: 'FTP' },
  ssh: { bg: '#111827', fg: '#a3e635', label: '>_' },
  ufw: { bg: '#b45309', fg: '#fff', label: 'Fw' },
  fail2ban: { bg: '#991b1b', fg: '#fff', label: 'F2B' },
  buildtools: { bg: '#f05033', fg: '#fff', label: 'Git' },
  nginx: { bg: '#009639', fg: '#fff', label: 'Nx' },
}
const m = computed(() => map[props.name ?? 'none'] ?? map.none!)
</script>

<template>
  <span
    class="rb"
    :style="{
      width: size + 'px',
      height: size + 'px',
      background: m.bg,
      color: m.fg,
      fontSize: Math.round(size * (m.label.length > 3 ? 0.27 : m.label.length > 2 ? 0.3 : 0.36)) + 'px',
      borderRadius: Math.round(size * 0.28) + 'px',
    }"
    >{{ m.label }}</span
  >
</template>

<style scoped>
.rb {
  display: inline-grid;
  place-items: center;
  font-weight: 750;
  letter-spacing: -0.02em;
  flex-shrink: 0;
  box-shadow: inset 0 0 0 1px rgba(255, 255, 255, 0.08);
}
</style>
