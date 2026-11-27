// The only module that talks to the server (AD-16). Components never call
// fetch; they use the queries and commands exported from web/src/data.

import { v7 as uuidv7 } from 'uuid'

/** AD-18 error codes. */
export type ErrorCode =
  | 'unauthenticated'
  | 'not_found'
  | 'forbidden'
  | 'stale_revision'
  | 'validation'
  | 'conflict'
  | 'locked'
  | 'non_ai'
  | 'trashed'
  | 'too_large'
  | 'rate_limited'
  | 'unavailable'

/** An AD-18 `{code, message, details}` error from the server. */
export class ApiError extends Error {
  readonly code: ErrorCode
  readonly status: number
  readonly details?: Record<string, unknown>

  constructor(status: number, code: ErrorCode, message: string, details?: Record<string, unknown>) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.code = code
    this.details = details
  }
}

function isErrorBody(v: unknown): v is { code: ErrorCode; message?: string; details?: Record<string, unknown> } {
  return typeof v === 'object' && v !== null && typeof (v as { code?: unknown }).code === 'string'
}

// Called when the server answers `unauthenticated` to anything but a
// sign-in attempt: the session expired or was revoked.
let unauthenticatedHandler: (() => void) | undefined

/** Registers what to do when the session is gone (App: clear cache, go to /login). */
export function onUnauthenticated(handler: (() => void) | undefined) {
  unauthenticatedHandler = handler
}

function failed(status: number, body: unknown, signingIn = false): ApiError {
  if (isErrorBody(body)) {
    if (body.code === 'unauthenticated' && !signingIn) unauthenticatedHandler?.()
    return new ApiError(status, body.code, body.message ?? '', body.details)
  }
  return new ApiError(status, 'unavailable', `HTTP ${status}`)
}

/** GET a JSON resource from the server. */
export async function getJSON<T>(path: string, signal?: AbortSignal): Promise<T> {
  let res: Response
  try {
    res = await fetch(path, { credentials: 'same-origin', headers: { Accept: 'application/json' }, signal })
  } catch (err) {
    if (err instanceof DOMException && err.name === 'AbortError') throw err
    throw new ApiError(0, 'unavailable', 'network error')
  }
  const body: unknown = await res.json().catch(() => undefined)
  if (!res.ok) throw failed(res.status, body)
  return body as T
}

export type Health = { status: string }

export const health = (signal?: AbortSignal) => getJSON<Health>('/healthz', signal)

// ---- session ----------------------------------------------------------------

export type SessionUser = { id: string; username: string; root: boolean }

/** GET /api/v1/session: whether root setup is pending, and who is signed in. */
export type Session = { setupRequired: boolean; user?: SessionUser; csrfToken?: string }

// The session's CSRF synchronizer token, sent on every command (AD-33). It
// lives in memory only and is replaced by every session read and sign-in.
let csrfToken: string | undefined

export function setCsrfToken(token: string | undefined) {
  csrfToken = token
}

export async function getSession(signal?: AbortSignal): Promise<Session> {
  const s = await getJSON<Session>('/api/v1/session', signal)
  setCsrfToken(s.csrfToken)
  return s
}

// ---- commands ---------------------------------------------------------------

/** This browser tab, sent with every command (AD-17). */
export const tabId = uuidv7()

export type CommandResponse<T> = { result: T; session?: Session }

/**
 * POST /api/v1/cmd/<name> with a fresh UUIDv7 commandId (or the given one,
 * for a retry) and the CSRF token.
 */
export async function command<T>(name: string, payload: object, commandId: string = uuidv7()): Promise<CommandResponse<T>> {
  let res: Response
  const headers: Record<string, string> = { 'Content-Type': 'application/json', Accept: 'application/json', 'X-Tab-Id': tabId }
  if (csrfToken) headers['X-CSRF-Token'] = csrfToken
  try {
    res = await fetch(`/api/v1/cmd/${name}`, {
      method: 'POST',
      credentials: 'same-origin',
      headers,
      body: JSON.stringify({ commandId, payload }),
    })
  } catch {
    throw new ApiError(0, 'unavailable', 'network error')
  }
  const body: unknown = await res.json().catch(() => undefined)
  if (!res.ok) throw failed(res.status, body, name === 'org.SignIn')
  const out = body as CommandResponse<T>
  if (out.session) setCsrfToken(out.session.csrfToken)
  return out
}

/** A new client-generated entity id (UUIDv7, AD-13). */
export const newId = () => uuidv7()

// ---- organizations ----------------------------------------------------------

export type OrgSummary = { id: string; name: string }
export type Workspace = { id: string; name: string; kbEnabled: boolean; kbId: string; homeFolderId: string }
export type OrgDetail = { id: string; name: string; mode?: 'solo' | 'team'; workspaces: Workspace[] }

export const getOrgs = (signal?: AbortSignal) => getJSON<{ orgs: OrgSummary[] }>('/api/v1/orgs', signal).then((r) => r.orgs)
export const getOrg = (id: string, signal?: AbortSignal) => getJSON<OrgDetail>(`/api/v1/orgs/${encodeURIComponent(id)}`, signal)
