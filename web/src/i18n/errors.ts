import { ApiError } from '../api/client'
import { i18n, locale, t } from './index'

export function errorMessage(e: unknown): string {
  if (e instanceof ApiError) {
    if (e.code) {
      const key = `errors.${e.code}`
      if (i18n.exists(key, { lng: locale.value })) return t(key, e.params)
    }
    return e.message || t('errors.requestFailed')
  }
  if (e instanceof Error && e.message) return e.message
  return t('errors.requestFailed')
}
