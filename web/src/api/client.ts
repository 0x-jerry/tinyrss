export class ApiError extends Error {
  status: number
  code?: string
  params?: Record<string, unknown>

  constructor(status: number, message: string, code?: string, params?: Record<string, unknown>) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.code = code
    this.params = params
  }
}

type AuthHooks = {
  getToken: () => string | null
  onUnauthorized: () => void
}

let hooks: AuthHooks = { getToken: () => null, onUnauthorized: () => {} }

export function configureAuth(h: AuthHooks) {
  hooks = h
}

interface ErrorBody {
  message: string
  code?: string
  params?: Record<string, unknown>
}

async function errorBody(res: Response): Promise<ErrorBody> {
  let message = `HTTP ${res.status}`
  let code: string | undefined
  let params: Record<string, unknown> | undefined
  try {
    const data: unknown = await res.json()
    if (data && typeof data === 'object') {
      const body = data as { error?: unknown; code?: unknown; params?: unknown }
      if (typeof body.error === 'string') message = body.error
      if (typeof body.code === 'string') code = body.code
      if (body.params && typeof body.params === 'object' && !Array.isArray(body.params)) {
        params = body.params as Record<string, unknown>
      }
    }
  } catch {
    /* fall back to the status text */
  }
  return { message, code, params }
}

/**
 * Typed fetch wrapper: attaches the Bearer token, maps non-2xx to an
 * ApiError with the backend's `error` message, `code` and `params`, and on 401
 * clears the token and lets the auth provider bounce to /login.
 */
export async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
  const headers: Record<string, string> = {}
  const isForm = body instanceof FormData
  if (body !== undefined && !isForm) headers['Content-Type'] = 'application/json'
  const token = hooks.getToken()
  if (token) headers['Authorization'] = `Bearer ${token}`

  const res = await fetch(path, {
    method,
    headers,
    body: body !== undefined ? (isForm ? (body as FormData) : JSON.stringify(body)) : undefined,
  })

  if (res.status === 401) {
    hooks.onUnauthorized()
    throw new ApiError(401, 'unauthorized', 'unauthorized')
  }

  if (!res.ok) {
    const body = await errorBody(res)
    throw new ApiError(res.status, body.message, body.code, body.params)
  }

  if (res.status === 204) return undefined as T
  return (await res.json()) as T
}

/**
 * Like request but returns the raw response text (for endpoints that serve
 * non-JSON bodies, e.g. OPML export).
 */
export async function requestText(method: string, path: string): Promise<string> {
  const headers: Record<string, string> = {}
  const token = hooks.getToken()
  if (token) headers['Authorization'] = `Bearer ${token}`

  const res = await fetch(path, { method, headers })

  if (res.status === 401) {
    hooks.onUnauthorized()
    throw new ApiError(401, 'unauthorized', 'unauthorized')
  }

  if (!res.ok) {
    const body = await errorBody(res)
    throw new ApiError(res.status, body.message, body.code, body.params)
  }

  return await res.text()
}
