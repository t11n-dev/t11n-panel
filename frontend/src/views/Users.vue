<script setup lang="ts">
import { ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { NButton, NCard, NTabs, NTabPane } from 'naive-ui'
import { Users, Database } from 'lucide-vue-next'
import PageHeader from '../components/PageHeader.vue'
import EmptyState from '../components/EmptyState.vue'
import PanelUsers from './users/PanelUsers.vue'
import SshAccess from './users/SshAccess.vue'
import FtpAccounts from './users/FtpAccounts.vue'
import { t } from '../i18n'

const route = useRoute()
const router = useRouter()
const tabs = ['panel', 'ssh', 'ftp', 'sql']
const tab = ref(tabs.includes(String(route.query.tab)) ? String(route.query.tab) : 'panel')
watch(tab, (v) => router.replace({ query: { tab: v } }))
</script>

<template>
  <div class="page">
    <PageHeader :title="t('nav.users')" :subtitle="t('users.subtitle')" :icon="Users" />
    <n-tabs v-model:value="tab" type="segment" animated>
      <n-tab-pane name="panel" :tab="t('users.panel')"><PanelUsers /></n-tab-pane>
      <n-tab-pane name="ssh" :tab="t('users.ssh')"><SshAccess /></n-tab-pane>
      <n-tab-pane name="ftp" :tab="t('users.ftp')"><FtpAccounts /></n-tab-pane>
      <n-tab-pane name="sql" :tab="t('users.sql')">
        <n-card><EmptyState :icon="Database" :title="t('users.sqlHint')"><n-button type="primary" @click="router.push('/databases')">{{ t('users.openDb') }}</n-button></EmptyState></n-card>
      </n-tab-pane>
    </n-tabs>
  </div>
</template>
