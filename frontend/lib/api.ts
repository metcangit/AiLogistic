import type { Session } from './types'

// Same-origin path: next.config.ts forwards /api/v1/* to the Go API.
const BASE = '/api/v1'

export class ApiError extends Error {
  constructor(
    public status: number,
    public code: string,
    message: string,
    /** Machine-readable extras, e.g. field errors or { current } for a refused status move. */
    public details?: Record<string, unknown>,
  ) {
    super(message)
    this.name = 'ApiError'
  }
}

// ---- access token (memory only; the refresh token lives in an HttpOnly cookie) ----

let accessToken: string | null = null

// ---- active branch (sent as X-Branch-Code; the API falls back to the user's default branch) ----

const BRANCH_KEY = 'ail.activeBranch'
let activeBranch: string | null = null
try {
  activeBranch = typeof localStorage !== 'undefined' ? localStorage.getItem(BRANCH_KEY) : null
} catch {}

export function getActiveBranch() {
  return activeBranch
}

export function setActiveBranch(code: string | null) {
  activeBranch = code
  try {
    if (code) localStorage.setItem(BRANCH_KEY, code)
    else localStorage.removeItem(BRANCH_KEY)
  } catch {}
}

let expiresAt = 0
let onSessionChange: ((s: Session | null) => void) | null = null

export function setSessionListener(fn: ((s: Session | null) => void) | null) {
  onSessionChange = fn
}

function storeSession(s: Session | null) {
  accessToken = s?.access_token ?? null
  // Refresh 30s early so requests never go out with an expiring token.
  expiresAt = s ? Date.now() + (s.expires_in - 30) * 1000 : 0
  onSessionChange?.(s)
}

/** The backend sets a readable `session_hint` cookie while a refresh cookie exists. */
export function hasSessionHint() {
  return typeof document !== 'undefined' && /(?:^|;\s*)session_hint=/.test(document.cookie)
}

export interface PageMeta { page: number; pageSize: number; total: number }

async function parse<T>(res: Response, withMeta = false): Promise<T> {
  if (res.status === 204) return undefined as T
  let body: { data?: T; meta?: PageMeta; error?: { code: string; message: string; details?: Record<string, unknown> } } | null = null
  try {
    body = await res.json()
  } catch {
    // Non-JSON (e.g. the API is down and the proxy returned an HTML error).
  }
  if (!res.ok || body?.error) {
    if (res.status === 429) {
      const wait = Number(res.headers.get('Retry-After')) || 60
      throw new ApiError(429, 'RATE_LIMITED', `Too many sign-in attempts. Try again in ${wait} seconds.`)
    }
    throw new ApiError(
      res.status,
      body?.error?.code ?? 'NETWORK_ERROR',
      body?.error?.message ??
        (res.status >= 500 ? 'The server is not responding. Check that the API is running.' : res.statusText),
      body?.error?.details,
    )
  }
  return (withMeta ? { data: body?.data, meta: body?.meta } : body?.data) as T
}

// ---- auth calls ----

export async function login(email: string, password: string) {
  const res = await fetch(`${BASE}/auth/login`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    credentials: 'include',
    body: JSON.stringify({ email, password }),
  })
  const session = await parse<Session>(res)
  storeSession(session)
  return session
}

let refreshing: Promise<Session | null> | null = null

/** Rotates the refresh cookie and gets a new access token. Concurrent callers share one request. */
export function refresh(): Promise<Session | null> {
  refreshing ??= (async () => {
    try {
      const res = await fetch(`${BASE}/auth/refresh`, { method: 'POST', credentials: 'include' })
      const session = await parse<Session>(res)
      storeSession(session)
      return session
    } catch (e) {
      if (e instanceof ApiError && e.status === 401) {
        storeSession(null)
        return null
      }
      throw e
    } finally {
      refreshing = null
    }
  })()
  return refreshing
}

export async function logout() {
  try {
    await fetch(`${BASE}/auth/logout`, { method: 'POST', credentials: 'include' })
  } finally {
    storeSession(null)
  }
}

export async function logoutAll() {
  await api<void>('/auth/logout-all', { method: 'POST' })
  storeSession(null)
}

// ---- authenticated requests ----

export async function api<T>(path: string, init: RequestInit = {}, withMeta = false): Promise<T> {
  if (!accessToken || Date.now() >= expiresAt) await refresh()
  // One key per action: a retry below (or a double click the API sees twice) replays the first answer.
  const writeKey = init.method && init.method !== 'GET' ? newKey() : null

  const send = () =>
    fetch(`${BASE}${path}`, {
      ...init,
      credentials: 'include',
      headers: {
        ...(init.body ? { 'Content-Type': 'application/json' } : {}),
        ...(accessToken ? { Authorization: `Bearer ${accessToken}` } : {}),
        ...(activeBranch ? { 'X-Branch-Code': activeBranch } : {}),
        ...(writeKey ? { 'Idempotency-Key': writeKey } : {}),
        ...init.headers,
      },
    })

  let res = await send()
  if (res.status === 401) {
    // Token may have been revoked or expired early: try one refresh, then give up.
    const session = await refresh()
    if (!session) throw new ApiError(401, 'UNAUTHORIZED', 'Your session has ended. Sign in again.')
    res = await send()
  }
  if (res.status === 403 && activeBranch) {
    // The saved branch was unassigned or deactivated: drop it and let the API use the default.
    const body = await res.clone().json().catch(() => null)
    if (body?.error?.message === 'Branch is not assigned or active') {
      setActiveBranch(null)
      res = await send()
    }
  }
  return parse<T>(res, withMeta)
}

/** A list endpoint that also reports how many rows exist in total. */
export const getPage = <T>(path: string) => api<{ data: T; meta?: PageMeta }>(path, {}, true)

export const get = <T>(path: string) => api<T>(path)
export const post = <T>(path: string, body: unknown) => api<T>(path, { method: 'POST', body: JSON.stringify(body) })
export const patch = <T>(path: string, body: unknown) => api<T>(path, { method: 'PATCH', body: JSON.stringify(body) })
export const put = <T>(path: string, body: unknown) => api<T>(path, { method: 'PUT', body: JSON.stringify(body) })
export const del = <T>(path: string) => api<T>(path, { method: 'DELETE' })

function newKey() {
  try {
    return crypto.randomUUID()
  } catch {
    return `${Date.now()}-${Math.random().toString(36).slice(2)}`
  }
}
