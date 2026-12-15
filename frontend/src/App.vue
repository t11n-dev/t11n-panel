<script setup lang="ts">
import { NConfigProvider, NMessageProvider, NDialogProvider, NNotificationProvider, NLoadingBarProvider, dateEnUS, dateViVN, enUS, viVN } from 'naive-ui'
import { naiveTheme, themeOverrides } from './theme'
import { locale } from './i18n'
import TaskModal from './components/TaskModal.vue'
</script>

<template>
  <n-config-provider :theme="naiveTheme" :theme-overrides="themeOverrides" :locale="locale === 'vi' ? viVN : enUS" :date-locale="locale === 'vi' ? dateViVN : dateEnUS">
    <n-loading-bar-provider>
      <n-message-provider placement="top-right">
        <n-notification-provider>
          <n-dialog-provider>
            <router-view />
            <TaskModal />
          </n-dialog-provider>
        </n-notification-provider>
      </n-message-provider>
    </n-loading-bar-provider>
  </n-config-provider>
</template>
