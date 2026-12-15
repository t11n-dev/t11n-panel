<script setup lang="ts">
import type { Component } from 'vue'
defineProps<{ title: string; subtitle?: string; icon?: Component }>()
</script>

<template>
  <div class="ph">
    <div class="row grow" style="gap: 14px; min-width: 0">
      <div v-if="icon" class="icon-tile"><component :is="icon" :size="20" /></div>
      <div class="grow">
        <h1>{{ title }}</h1>
        <p v-if="subtitle" class="muted">{{ subtitle }}</p>
        <slot name="meta" />
      </div>
    </div>
    <div class="actions"><slot /></div>
  </div>
</template>

<style scoped>
.ph {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  margin-bottom: 22px;
  flex-wrap: wrap;
}
h1 {
  margin: 0;
  font-size: 22px;
  font-weight: 700;
  letter-spacing: -0.02em;
}
p {
  margin: 3px 0 0;
  font-size: 13.5px;
}
.actions {
  display: flex;
  gap: 8px;
  flex-wrap: wrap;
}
</style>
