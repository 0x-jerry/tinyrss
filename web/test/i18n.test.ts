import { afterEach, describe, expect, it } from 'vitest'
import { detectLocale, i18n, locale, normalizeLocale, setLocale, t } from '../src/i18n'
import en from '../src/i18n/locales/en'
import zhCN from '../src/i18n/locales/zh-CN'

type Catalog = { [key: string]: string | Catalog }

function flatten(tree: Catalog, prefix = ''): Record<string, string> {
  const out: Record<string, string> = {}
  for (const [key, value] of Object.entries(tree)) {
    const path = prefix ? `${prefix}.${key}` : key
    if (typeof value === 'string') out[path] = value
    else Object.assign(out, flatten(value, path))
  }
  return out
}

function placeholders(value: string): string[] {
  return [...value.matchAll(/\{\{\s*([\w]+)\s*\}\}/g)].map((m) => m[1]).sort()
}

describe('locale detection', () => {
  it('normalizes supported language tags', () => {
    expect(normalizeLocale('zh')).toBe('zh-CN')
    expect(normalizeLocale('zh-TW')).toBe('zh-CN')
    expect(normalizeLocale('zh-Hans-CN')).toBe('zh-CN')
    expect(normalizeLocale('en-US')).toBe('en')
    expect(normalizeLocale('fr')).toBeNull()
    expect(normalizeLocale('')).toBeNull()
  })

  it('prefers a stored locale, then the browser order, then English', () => {
    expect(detectLocale('en', ['zh-CN'])).toBe('en')
    expect(detectLocale(null, ['fr-FR', 'zh-CN', 'en-US'])).toBe('zh-CN')
    expect(detectLocale(null, ['fr-FR'])).toBe('en')
    expect(detectLocale('bogus', [])).toBe('en')
  })
})

describe('i18n catalog', () => {
  const enKeys = flatten(en as Catalog)
  const zhKeys = flatten(zhCN as Catalog)

  it('has the same keys in every locale', () => {
    expect(Object.keys(zhKeys).sort()).toEqual(Object.keys(enKeys).sort())
  })

  it('has no empty values', () => {
    for (const [key, value] of Object.entries(enKeys)) expect(value.trim(), key).not.toBe('')
    for (const [key, value] of Object.entries(zhKeys)) expect(value.trim(), key).not.toBe('')
  })

  it('keeps interpolation placeholders in sync', () => {
    for (const key of Object.keys(enKeys)) {
      expect(placeholders(zhKeys[key]), key).toEqual(placeholders(enKeys[key]))
    }
  })

  it('resolves every key through i18next', () => {
    for (const key of Object.keys(enKeys)) expect(i18n.exists(key), key).toBe(true)
  })
})

describe('language switching', () => {
  afterEach(() => setLocale('en'))

  it('changes translated strings and the active locale', () => {
    setLocale('en')
    expect(t('common.cancel')).toBe('Cancel')
    setLocale('zh-CN')
    expect(locale.value).toBe('zh-CN')
    expect(t('common.cancel')).toBe('取消')
  })
})
