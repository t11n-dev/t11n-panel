<script setup lang="ts">
import { computed } from 'vue'

// Tiny dependency-free SVG area chart (keeps the bundle small).
const props = withDefaults(
  defineProps<{
    series: { values: number[]; color: string; label?: string }[]
    height?: number
    max?: number
    format?: (v: number) => string
  }>(),
  { height: 140 },
)

const W = 600
const peak = computed(() => props.max ?? Math.max(1, ...props.series.flatMap((s) => s.values)) * 1.15)

function path(values: number[], close: boolean) {
  if (values.length < 2) return ''
  const h = props.height
  const step = W / (values.length - 1)
  const pts = values.map((v, i) => [i * step, h - (Math.min(v, peak.value) / peak.value) * (h - 6) - 2] as const)
  let d = `M${pts[0]![0]},${pts[0]![1]}`
  for (let i = 1; i < pts.length; i++) {
    const [x0, y0] = pts[i - 1]!
    const [x1, y1] = pts[i]!
    const cx = (x0 + x1) / 2
    d += ` C${cx},${y0} ${cx},${y1} ${x1},${y1}`
  }
  return close ? `${d} L${W},${h} L0,${h} Z` : d
}
const uid = Math.random().toString(36).slice(2, 8)
</script>

<template>
  <svg :viewBox="`0 0 ${W} ${height}`" preserveAspectRatio="none" class="chart" :style="{ height: height + 'px' }">
    <defs>
      <linearGradient v-for="(s, i) in series" :id="`g-${uid}-${i}`" :key="i" x1="0" y1="0" x2="0" y2="1">
        <stop offset="0" :stop-color="s.color" stop-opacity="0.35" />
        <stop offset="1" :stop-color="s.color" stop-opacity="0" />
      </linearGradient>
    </defs>
    <line v-for="g in 3" :key="g" x1="0" :x2="W" :y1="(height / 4) * g" :y2="(height / 4) * g" class="grid" />
    <template v-for="(s, i) in series" :key="i">
      <path :d="path(s.values, true)" :fill="`url(#g-${uid}-${i})`" />
      <path :d="path(s.values, false)" :stroke="s.color" fill="none" stroke-width="2" vector-effect="non-scaling-stroke" />
    </template>
  </svg>
</template>

<style scoped>
.chart {
  width: 100%;
  display: block;
}
.grid {
  stroke: var(--border);
  stroke-dasharray: 3 5;
  vector-effect: non-scaling-stroke;
}
</style>
