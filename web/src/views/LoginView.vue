<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { useStore } from '../store'
import { useApiToast } from '../api/useApiToast'
import { useI18n } from '../i18n/useI18n'
import type { Locale } from '../i18n'
import LoginForm from '../components/shared/LoginForm.vue'
import AppMark from '../components/shared/AppMark.vue'
import Select, { type SelectOption } from '../components/shared/Select.vue'

const { auth } = useStore()
const router = useRouter()
const toast = useApiToast()
const { t, locale, setLocale } = useI18n()
const checking = ref(true)

const languageOptions: SelectOption<Locale>[] = [
  { value: 'en', label: 'English' },
  { value: 'zh-CN', label: '简体中文' },
]

const language = computed({
  get: () => locale.value,
  set: (value) => setLocale(value),
})

onMounted(async () => {
  try {
    const ok = await auth.probe()
    if (ok) router.replace('/')
    else checking.value = false
  } catch (e) {
    toast.fromError(e)
    checking.value = false
  }
})

function onLogin(token: string) {
  auth.login(token)
  router.replace('/')
}
</script>

<template>
  <main class="login">
    <div class="login__card">
      <div class="login__brand"><AppMark :size="22" /> TinyRSS</div>
      <p class="login__hint">
        {{ t('auth.protectedHint') }}
      </p>
      <p v-if="checking" class="login__hint login__hint--muted">{{ t('auth.checking') }}</p>
      <LoginForm v-else @submit="onLogin" />
      <label class="login__language">
        <span class="login__language-label">{{ t('common.language') }}</span>
        <Select
          v-model="language"
          class="login__language-control"
          :options="languageOptions"
          :aria-label="t('common.language')"
        />
      </label>
    </div>
  </main>
</template>

<style scoped>
.login {
  display: flex;
  align-items: center;
  justify-content: center;
  height: 100%;
  background: var(--bg-subtle);
}
.login__card {
  width: 380px;
  padding: 28px;
  border-radius: 12px;
  background: var(--surface);
  box-shadow: 0 8px 30px rgba(20, 30, 50, 0.12);
}
.login__brand {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 18px;
  font-weight: 700;
  color: var(--accent);
  margin-bottom: 14px;
}
.login__hint {
  margin: 0 0 16px;
  color: var(--text-muted);
  font-size: 13.5px;
  line-height: 1.5;
}
.login__hint--muted {
  color: var(--text-faint);
}
.login__language {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  margin-top: 18px;
  color: var(--text-faint);
  font-size: 12px;
}
.login__language-control {
  width: 140px;
}
@media (max-width: 768px) {
  .login { padding: 16px; }
  .login__card { width: 100%; max-width: 400px; padding: 20px; }
}
</style>
