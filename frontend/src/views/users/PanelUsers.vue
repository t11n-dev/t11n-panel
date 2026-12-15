<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { NButton, NCard, NModal, NForm, NFormItem, NInput, NTag } from 'naive-ui'
import { Plus, KeyRound, Trash2 } from 'lucide-vue-next'
import { get, post, del, formatDate } from '../../api'
import { session } from '../../session'
import { useUi } from '../../composables/ui'
import { t } from '../../i18n'

interface U { id: number; username: string; totp: boolean; created_at: number }
const { run, confirm } = useUi()
const users = ref<U[]>([])
const load = async () => (users.value = (await run(() => get<U[]>('/users'))) ?? [])
onMounted(load)

// id 0 = create
const form = ref<{ id: number; username: string; password: string } | null>(null)
async function save() {
  const f = form.value!
  const ok = f.id
    ? await run(() => post(`/users/${f.id}/password`, { password: f.password }), t('users.pwSaved'))
    : await run(() => post('/users', { username: f.username, password: f.password }), t('users.created'))
  if (!ok) return
  form.value = null
  load()
}
async function remove(u: U) {
  if (!(await confirm({ title: t('users.delete'), content: t('users.deleteConfirm', { n: u.username }), danger: true }))) return
  await run(() => del(`/users/${u.id}`), t('users.deleted'))
  load()
}
</script>

<template>
  <n-card>
    <div class="row-between" style="margin-bottom: 10px">
      <span class="muted">{{ t('users.panelHint') }}</span>
      <n-button type="primary" @click="form = { id: 0, username: '', password: '' }"><Plus :size="16" style="margin-right: 6px" />{{ t('users.new') }}</n-button>
    </div>
    <div v-for="u in users" :key="u.id" class="row" style="padding: 11px 0; border-top: 1px solid var(--border)">
      <div class="icon-tile">{{ u.username.slice(0, 1).toUpperCase() }}</div>
      <div class="grow"><b>{{ u.username }}</b><div class="muted small">{{ formatDate(u.created_at) }}</div></div>
      <n-tag v-if="u.totp" size="small" type="success" round :bordered="false">{{ t('users.twofa') }}</n-tag>
      <n-tag v-if="u.username === session.user" size="small" round :bordered="false">{{ t('users.you') }}</n-tag>
      <template v-else>
        <n-button size="small" quaternary :title="t('users.setPassword')" :aria-label="t('users.setPassword')" @click="form = { id: u.id, username: u.username, password: '' }"><KeyRound :size="15" /></n-button>
        <n-button size="small" quaternary type="error" :aria-label="t('users.delete')" @click="remove(u)"><Trash2 :size="15" /></n-button>
      </template>
    </div>

    <n-modal :show="!!form" preset="card" :title="form?.id ? t('users.setPassword') : t('users.new')" style="max-width: 420px" :bordered="false" @update:show="(v: boolean) => !v && (form = null)">
      <n-form v-if="form" label-placement="top" @submit.prevent="save">
        <n-form-item :label="t('login.username')"><n-input v-model:value="form.username" :disabled="!!form.id" autocomplete="off" /></n-form-item>
        <n-form-item :label="t('login.password')" :feedback="t('account.pwTooShort')"><n-input v-model:value="form.password" type="password" show-password-on="click" autocomplete="new-password" /></n-form-item>
        <n-button type="primary" block attr-type="submit" :disabled="form.password.length < 10 || !form.username" style="margin-top: 14px">{{ t('common.save') }}</n-button>
      </n-form>
    </n-modal>
  </n-card>
</template>
