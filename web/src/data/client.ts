// The only module that talks to the server (AD-16). Components never call
// fetch; they use the queries and commands exported from web/src/data.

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
  if (!res.ok) {
    if (isErrorBody(body)) throw new ApiError(res.status, body.code, body.message ?? '', body.details)
    throw new ApiError(res.status, 'unavailable', `HTTP ${res.status}`)
  }
  return body as T
}

export type Health = { status: string }

export const health = (signal?: AbortSignal) => getJSON<Health>('/healthz', signal)
