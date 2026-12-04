import { computed, readonly } from 'vue'
import { locale, setLocale, t, type Locale } from './index'

export function useI18n() {
  const intlLocale = computed(() => (locale.value === 'zh-CN' ? 'zh-CN' : 'en-US'))

  return {
    t,
    locale: readonly(locale),
    intlLocale,
    setLocale: (next: Locale) => setLocale(next),
  }
}
