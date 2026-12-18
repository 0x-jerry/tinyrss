// A site favicon is resolved from a single http(s) URL and loaded through
// TinyRSS's own /api/favicon proxy, which fronts Google's favicon service.
// Deriving the host here keeps the browser same-origin.

const SIZES = [16, 32, 64, 128, 256] as const

// siteHost returns the host to look up an icon for when the URL is a usable
// http(s) URL, else null. Only http(s) URLs are honored so a stray
// javascript:/data: value can never be used.
export function siteHost(url: string | null | undefined): string | null {
  if (!url) return null
  try {
    const u = new URL(url)
    if ((u.protocol === 'http:' || u.protocol === 'https:') && u.hostname) {
      return u.hostname
    }
  } catch {
    // ignore malformed URL
  }
  return null
}

// clampIconSize snaps a requested size to the nearest bucket the favicon service
// supports.
export function clampIconSize(size: number): number {
  if (!Number.isFinite(size)) return 32
  let best: number = SIZES[0]
  for (const s of SIZES) {
    if (Math.abs(s - size) < Math.abs(best - size)) best = s
  }
  return best
}

// siteFaviconUrl builds the same-origin proxy URL for a site's icon, or null
// when no host can be derived (the caller should fall back to a glyph).
export function siteFaviconUrl(url: string | null | undefined, size = 32): string | null {
  const host = siteHost(url)
  if (!host) return null
  return `/api/favicon?domain=${encodeURIComponent(host)}&sz=${clampIconSize(size)}`
}
