<script setup lang="ts">
import type { Component } from 'vue'
defineProps<{ icon?: Component; title: string; description?: string }>()
</script>

<template>
  <div class="empty">
    <div v-if="icon" class="halo"><component :is="icon" :size="26" /></div>
    <h3>{{ title }}</h3>
    <p v-if="description" class="muted">{{ description }}</p>
    <div class="row" style="justify-content: center"><slot /></div>
  </div>
</template>

<style scoped>
.empty {
  text-align: center;
  padding: 48px 20px;
}
.halo {
  width: 60px;
  height: 60px;
  border-radius: 18px;
  margin: 0 auto 14px;
  display: grid;
  place-items: center;
  color: #fff;
  background: var(--brand-grad);
  box-shadow: 0 12px 30px -10px var(--glow);
}
h3 {
  margin: 0 0 6px;
  font-size: 16px;
}
p {
  margin: 0 auto 18px;
  max-width: 440px;
  font-size: 13.5px;
  line-height: 1.55;
}
</style>
