import { describe, it, expect } from 'vitest'
import { siteHost, siteFaviconUrl, clampIconSize } from '../src/helpers/siteFavicon'

describe('siteHost', () => {
  it('uses the url host', () => {
    expect(siteHost('https://site.example/post/1')).toBe('site.example')
  })

  it('returns null for missing or non-http(s) urls', () => {
    expect(siteHost(null)).toBeNull()
    expect(siteHost('')).toBeNull()
    expect(siteHost('javascript:alert(1)')).toBeNull()
    expect(siteHost('data:x')).toBeNull()
    expect(siteHost('ftp://a.b/c')).toBeNull()
  })

  it('returns null for malformed urls', () => {
    expect(siteHost('http://[')).toBeNull()
  })
})

describe('clampIconSize', () => {
  it('snaps to the nearest supported bucket', () => {
    expect(clampIconSize(14)).toBe(16)
    expect(clampIconSize(999)).toBe(256)
    expect(clampIconSize(40)).toBe(32)
    expect(clampIconSize(100)).toBe(128)
    expect(clampIconSize(NaN)).toBe(32)
  })
})

describe('siteFaviconUrl', () => {
  it('builds the same-origin proxy url with the encoded host', () => {
    expect(siteFaviconUrl('https://site.example/post/1')).toBe('/api/favicon?domain=site.example&sz=32')
  })

  it('clamps the size parameter', () => {
    expect(siteFaviconUrl('https://site.example/', 999)).toBe('/api/favicon?domain=site.example&sz=256')
  })

  it('returns null when no host can be derived', () => {
    expect(siteFaviconUrl(null)).toBeNull()
    expect(siteFaviconUrl('')).toBeNull()
    expect(siteFaviconUrl('javascript:alert(1)')).toBeNull()
  })
})
