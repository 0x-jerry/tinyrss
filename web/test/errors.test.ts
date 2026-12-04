import { afterEach, describe, expect, it } from 'vitest'
import { ApiError } from '../src/api/client'
import { errorMessage } from '../src/i18n/errors'
import { setLocale } from '../src/i18n'

describe('errorMessage', () => {
  afterEach(() => setLocale('en'))

  it('translates a known backend code', () => {
    setLocale('zh-CN')
    expect(errorMessage(new ApiError(400, 'feed_url is required', 'feed_url_required'))).toBe('请输入订阅源 URL。')
  })

  it('interpolates params', () => {
    setLocale('en')
    expect(
      errorMessage(new ApiError(502, 'Could not load page: boom', 'page_load_failed', { detail: 'boom' })),
    ).toBe('Could not load the page: boom')
  })

  it('falls back to the server message for unknown codes', () => {
    setLocale('en')
    expect(errorMessage(new ApiError(400, 'custom backend message', 'unknown_code'))).toBe('custom backend message')
  })

  it('keeps plain error messages', () => {
    expect(errorMessage(new Error('boom'))).toBe('boom')
  })
})
