<script setup lang="ts">
import { nextTick, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { NForm, NFormItem, NInput, NButton, NAlert, NDropdown } from 'naive-ui'
import { Rocket, Globe, Database, ShieldCheck, Languages, Sun, Moon } from 'lucide-vue-next'
import AppLogo from '../components/AppLogo.vue'
import { login, ApiError } from '../api'
import { session } from '../session'
import { t, locale, locales, setLocale } from '../i18n'
import { isDark, setThemeMode } from '../theme'

const router = useRouter()
const route = useRoute()
const username = ref('admin')
const password = ref('')
const code = ref('')
const needCode = ref(false)
const error = ref('')
const loading = ref(false)
const codeInput = ref<InstanceType<typeof NInput>>()

async function submit() {
  error.value = ''
  loading.value = true
  try {
    const me = await login(username.value, password.value, needCode.value ? code.value : undefined)
    session.user = me.username
    session.checked = false
    router.replace((route.query.next as string) || '/')
  } catch (e) {
    const err = e as ApiError
    if (err.data?.totp_required && !needCode.value) {
      needCode.value = true
      nextTick(() => codeInput.value?.focus())
    } else error.value = err.message
  } finally {
    loading.value = false
  }
}

const features = [
  { icon: Rocket, key: 'login.f1' },
  { icon: Globe, key: 'login.f2' },
  { icon: Database, key: 'login.f3' },
  { icon: ShieldCheck, key: 'login.f4' },
]
</script>

<template>
  <div class="login">
    <aside class="hero">
      <div class="glow" />
      <AppLogo :size="38" class="logo" />
      <div class="pitch">
        <h1>{{ t('login.headline') }}</h1>
        <p>{{ t('login.sub') }}</p>
        <ul>
          <li v-for="f in features" :key="f.key"><component :is="f.icon" :size="18" />{{ t(f.key) }}</li>
        </ul>
      </div>
      <div class="foot">© t11n panel</div>
    </aside>

    <main class="form-side">
      <div class="tools">
        <n-dropdown :options="locales.map((l) => ({ key: l.value, label: l.label }))" :value="locale" @select="setLocale">
          <n-button quaternary circle><Languages :size="18" /></n-button>
        </n-dropdown>
        <n-button quaternary circle @click="setThemeMode(isDark ? 'light' : 'dark')">
          <component :is="isDark ? Sun : Moon" :size="18" />
        </n-button>
      </div>
      <div class="box">
        <AppLogo :size="34" class="mobile-logo" />
        <h2>{{ needCode ? t('login.twoFactor') : t('login.welcome') }}</h2>
        <p class="muted">{{ needCode ? t('login.twoFactorSub') : t('login.welcomeSub') }}</p>
        <n-form @submit.prevent="submit">
          <template v-if="!needCode">
            <n-form-item :label="t('login.username')">
              <n-input v-model:value="username" size="large" autocomplete="username" />
            </n-form-item>
            <n-form-item :label="t('login.password')">
              <n-input v-model:value="password" size="large" type="password" show-password-on="click" autocomplete="current-password" @keyup.enter="submit" />
            </n-form-item>
          </template>
          <n-form-item v-else :label="t('login.code')">
            <n-input ref="codeInput" v-model:value="code" size="large" maxlength="6" placeholder="123456" inputmode="numeric" autocomplete="one-time-code" class="mono" @keyup.enter="submit" />
          </n-form-item>
          <n-alert v-if="error" type="error" :show-icon="false" style="margin-bottom: 14px">{{ error }}</n-alert>
          <n-button type="primary" size="large" block :loading="loading" attr-type="submit">{{ t('login.submit') }}</n-button>
          <n-button v-if="needCode" quaternary block style="margin-top: 8px" @click="needCode = false; code = ''">{{ t('common.back') }}</n-button>
        </n-form>
      </div>
    </main>
  </div>
</template>

<style scoped>
.login {
  display: grid;
  grid-template-columns: minmax(380px, 1fr) minmax(400px, 1fr);
  min-height: 100%;
}
.hero {
  position: relative;
  overflow: hidden;
  padding: 40px 48px;
  display: flex;
  flex-direction: column;
  color: #e6e8ee;
  background:
    radial-gradient(1200px 600px at -10% -10%, rgba(99, 102, 241, 0.35), transparent 60%),
    radial-gradient(800px 500px at 110% 110%, rgba(6, 182, 212, 0.28), transparent 60%),
    #0b0d12;
}
.hero :deep(.dim) {
  color: #8b93a7;
}
.glow {
  position: absolute;
  inset: 0;
  background-image: linear-gradient(rgba(255, 255, 255, 0.035) 1px, transparent 1px),
    linear-gradient(90deg, rgba(255, 255, 255, 0.035) 1px, transparent 1px);
  background-size: 44px 44px;
  mask-image: radial-gradient(ellipse at 30% 40%, #000 30%, transparent 75%);
}
.logo,
.pitch,
.foot {
  position: relative;
}
.pitch {
  margin: auto 0;
  max-width: 480px;
}
.pitch h1 {
  font-size: 38px;
  line-height: 1.15;
  letter-spacing: -0.03em;
  margin: 0 0 14px;
  background: linear-gradient(120deg, #fff 30%, #a5b4fc 70%, #67e8f9);
  -webkit-background-clip: text;
  background-clip: text;
  color: transparent;
}
.pitch p {
  color: #a3aabd;
  font-size: 16px;
  line-height: 1.6;
  margin: 0 0 28px;
}
.pitch ul {
  list-style: none;
  padding: 0;
  margin: 0;
  display: grid;
  gap: 14px;
}
.pitch li {
  display: flex;
  align-items: center;
  gap: 12px;
  color: #c4c9d6;
}
.pitch li :deep(svg) {
  color: #a5b4fc;
  padding: 7px;
  box-sizing: content-box;
  border-radius: 10px;
  background: rgba(99, 102, 241, 0.15);
}
.foot {
  color: #5b6377;
  font-size: 12.5px;
}
.form-side {
  position: relative;
  display: grid;
  place-items: center;
  padding: 32px 20px;
}
.tools {
  position: absolute;
  top: 16px;
  right: 16px;
  display: flex;
  gap: 4px;
}
.box {
  width: 100%;
  max-width: 380px;
}
.box h2 {
  margin: 0 0 6px;
  font-size: 26px;
  letter-spacing: -0.02em;
}
.box > p {
  margin: 0 0 26px;
}
.mobile-logo {
  display: none;
  margin-bottom: 24px;
}
@media (max-width: 860px) {
  .login {
    grid-template-columns: 1fr;
  }
  .hero {
    display: none;
  }
  .mobile-logo {
    display: inline-flex;
  }
}
</style>
