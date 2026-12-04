import { ref } from 'vue'
import { createInstance, type i18n as I18n } from 'i18next'
import en from './locales/en'
import zhCN from './locales/zh-CN'

export type Locale = 'en' | 'zh-CN'

export const SUPPORTED_LOCALES: readonly Locale[] = ['en', 'zh-CN']
export const LOCALE_STORAGE_KEY = 'tinyrss.lang'

export function normalizeLocale(raw: string | null | undefined): Locale | null {
  const value = (raw ?? '').trim().toLowerCase()
  if (!value) return null
  if (value === 'en' || value.startsWith('en-')) return 'en'
  if (value === 'zh' || value.startsWith('zh-')) return 'zh-CN'
  return null
}

export function detectLocale(stored: string | null, languages: readonly string[]): Locale {
  const saved = normalizeLocale(stored)
  if (saved) return saved
  for (const language of languages) {
    const detected = normalizeLocale(language)
    if (detected) return detected
  }
  return 'en'
}

function readStoredLocale(): string | null {
  try {
    return localStorage.getItem(LOCALE_STORAGE_KEY)
  } catch {
    return null
  }
}

function storeLocale(locale: Locale) {
  try {
    localStorage.setItem(LOCALE_STORAGE_KEY, locale)
  } catch {
    /* storage unavailable — keep the in-memory locale */
  }
}

function browserLanguages(): readonly string[] {
  if (typeof navigator === 'undefined') return []
  if (navigator.languages?.length) return navigator.languages
  return navigator.language ? [navigator.language] : []
}

function applyDocumentLang(locale: Locale) {
  if (typeof document !== 'undefined') document.documentElement.lang = locale
}

export const i18n: I18n = createInstance()
export const locale = ref<Locale>('en')

let started = false

export function initI18n() {
  if (started) return
  started = true

  const initial = detectLocale(readStoredLocale(), browserLanguages())
  locale.value = initial
  applyDocumentLang(initial)

  i18n.init({
    resources: {
      en: { translation: en },
      'zh-CN': { translation: zhCN },
    },
    lng: initial,
    fallbackLng: 'en',
    supportedLngs: SUPPORTED_LOCALES,
    defaultNS: 'translation',
    initAsync: false,
    returnEmptyString: false,
    interpolation: { escapeValue: false },
  })

  i18n.on('languageChanged', (next) => {
    const normalized = normalizeLocale(next)
    if (!normalized) return
    locale.value = normalized
    applyDocumentLang(normalized)
  })
}

export function t(key: string, options: Record<string, unknown> = {}): string {
  return (i18n.t as unknown as (key: string, options?: Record<string, unknown>) => string)(key, {
    lng: locale.value,
    ...options,
  })
}

export function setLocale(next: unknown): void {
  const normalized = normalizeLocale(typeof next === 'string' ? next : '')
  if (!normalized) return
  locale.value = normalized
  storeLocale(normalized)
  applyDocumentLang(normalized)
  void i18n.changeLanguage(normalized)
}

initI18n()
