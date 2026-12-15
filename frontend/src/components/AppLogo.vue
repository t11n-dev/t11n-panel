<script setup lang="ts">
withDefaults(defineProps<{ size?: number; wordmark?: boolean }>(), { size: 32, wordmark: true })
</script>

<template>
  <span class="logo">
    <svg :width="size" :height="size" viewBox="0 0 64 64" aria-hidden="true">
      <defs>
        <linearGradient id="t11n-g" x1="0" y1="0" x2="1" y2="1">
          <stop offset="0" stop-color="#6366F1" />
          <stop offset="1" stop-color="#06B6D4" />
        </linearGradient>
      </defs>
      <rect width="64" height="64" rx="15" fill="url(#t11n-g)" />
      <path
        fill="#fff"
        d="M26 13h9.5v9.5H45v8.5h-9.5v13.2c0 2.4 1.5 3.8 3.9 3.8H45V57h-7.3C30.7 57 26 52.6 26 45.6V31h-6v-8.5h6z"
      />
      <circle cx="48.5" cy="15.5" r="4.5" fill="#fff" fill-opacity=".9" />
    </svg>
    <span v-if="wordmark" class="word">t11n<span class="dim">panel</span></span>
  </span>
</template>

<style scoped>
.logo {
  display: inline-flex;
  align-items: center;
  gap: 10px;
}
.word {
  font-weight: 750;
  font-size: 18px;
  letter-spacing: -0.02em;
}
.dim {
  font-weight: 500;
  color: var(--muted);
  margin-left: 4px;
}
</style>
