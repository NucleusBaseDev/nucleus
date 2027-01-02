// The only module that talks to the server (AD-16). Components never call
// fetch; they use the queries and commands exported from web/src/data.

import { trackWrite } from './build'
import { v7 as uuidv7 } from 'uuid'
import { canWrite, dataEpoch, epochHeader, epochObserver } from './epoch'
import type {
  AccessJSON,
  ActivityAction,
  ActivityItemKind,
  ActivityListJSON,
  AttributeListJSON,
  BacklinksJSON,
  BackupDestination,
  BackupS3,
  BackupState,
  ErrorBody,
  ErrorCode,
  Health,
  IssueLinksJSON,
  IssueListJSON,
  IssueOverviewJSON,
  IssueViewJSON,
  MembersJSON,
  OrgDetail,
  OrgsJSON,
  PageJSON,
  Priority,
  ProjectListJSON,
  ResourceKind,
  Session,
  TimelineJSON,
  TitlesJSON,
  TokenListJSON,
  TreeJSON,
  UsersJSON,
  VersionItemKind,
  VersionListJSON,
  VersionPreviewJSON,
} from './api.gen'

// The response types, generated from the Go structs (dev api-types).
export * from './api.gen'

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

/**
 * The item isn't there for this user: missing, not allowed, or in the trash.
 * Screens answer all three alike, so none gives the others away.
 */
export const isNotFound = (err: unknown) => err instanceof ApiError && (err.code === 'not_found' || err.code === 'trashed')

function isErrorBody(v: unknown): v is Pick<ErrorBody, 'code'> & Partial<ErrorBody> {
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

let checkBuild: ((version: string | null, session: boolean) => void) | undefined

/** The first mismatch offers one upgrade. A restore always takes precedence. */
export function onBuildChange(build: string, changed: (initialSession: boolean) => void) {
  let first = true
  checkBuild = (version, session) => {
    if (build && version && version !== build) {
      checkBuild = undefined
      changed(first && session)
    }
    first = false
  }
}

function checkEpoch(response: Response, observeEpoch: ReturnType<typeof epochObserver>) {
  const neverRestored = response.headers?.get('X-Nucleus-Data-Restored') === 'false'
  if (!observeEpoch(response.headers?.get(epochHeader), neverRestored)) throw new ApiError(409, 'conflict', 'Data restored. Reloading.')
}

function prepareWrite(headers: Record<string, string>) {
  if (!canWrite()) throw new ApiError(409, 'conflict', 'Data restored. Reloading.')
  const epoch = dataEpoch()
  if (epoch) headers[epochHeader] = epoch
  if (csrfToken) headers['X-CSRF-Token'] = csrfToken
}

/** GET a JSON resource from the server. */
export async function getJSON<T>(path: string, signal?: AbortSignal): Promise<T> {
  const observe = epochObserver()
  let res: Response
  try {
    res = await fetch(path, { credentials: 'same-origin', headers: { Accept: 'application/json' }, signal })
  } catch (err) {
    if (err instanceof DOMException && err.name === 'AbortError') throw err
    throw new ApiError(0, 'unavailable', 'network error')
  }
  checkEpoch(res, observe)
  const body: unknown = await res.json().catch(() => undefined)
  checkBuild?.(res.headers?.get('X-Nucleus-Build'), path === '/api/v1/session' && res.ok && !signal?.aborted)
  if (signal?.aborted) throw new DOMException('Aborted', 'AbortError')
  if (!res.ok) throw failed(res.status, body)
  return body as T
}

export const health = (signal?: AbortSignal) => getJSON<Health>('/healthz', signal)

// ---- session ----------------------------------------------------------------

// The session's CSRF synchronizer token, sent on every command (AD-33). It
// lives in memory only and is replaced by every session read and sign-in.
let csrfToken: string | undefined
let csrfGeneration = 0

export function setCsrfToken(token: string | undefined) {
  csrfToken = token
  csrfGeneration++
}

export async function getSession(signal?: AbortSignal): Promise<Session> {
  const generation = csrfGeneration
  const s = await getJSON<Session>('/api/v1/session', signal)
  if (!signal?.aborted && generation === csrfGeneration) setCsrfToken(s.csrfToken)
  return s
}

// ---- commands ---------------------------------------------------------------

/** This browser tab, sent with every command (AD-17). */
export const tabId = uuidv7()

/** Written by hand: each command has its own result, and the server puts the two together from a map. */
export type CommandResponse<T> = { result: T; session?: Session }

/**
 * POST /api/v1/cmd/<name> with a fresh UUIDv7 commandId (or the given one,
 * for a retry) and the CSRF token.
 */
let refusedListener: ((orgId: string) => void) | undefined

/**
 * Called when a command in an organization is refused (403 or 404): the
 * user's roles may have changed, so the client reads them again.
 */
export function setCommandRefusedListener(fn: ((orgId: string) => void) | undefined) {
  refusedListener = fn
}

export function command<T>(
  name: string,
  payload: object,
  commandId: string = uuidv7(),
  opts: { keepalive?: boolean } = {},
): Promise<CommandResponse<T>> {
  return trackWrite(() => sendCommand<T>(name, payload, commandId, opts))
}

async function sendCommand<T>(
  name: string,
  payload: object,
  commandId: string = uuidv7(),
  opts: { keepalive?: boolean } = {},
): Promise<CommandResponse<T>> {
  const observe = epochObserver()
  let res: Response
  const headers: Record<string, string> = { 'Content-Type': 'application/json', Accept: 'application/json', 'X-Tab-Id': tabId }
  prepareWrite(headers)
  const request = JSON.stringify({ commandId, payload })
  try {
    res = await fetch(`/api/v1/cmd/${name}`, {
      method: 'POST',
      credentials: 'same-origin',
      headers,
      body: request,
      // A request sent while the tab closes (pagehide) may outlive the page;
      // browsers cap keepalive bodies at 64 KiB (UTF-8 bytes).
      keepalive: !!opts.keepalive && new TextEncoder().encode(request).byteLength < 60_000,
    })
  } catch {
    throw new ApiError(0, 'unavailable', 'network error')
  }
  checkEpoch(res, observe)
  const body: unknown = await res.json().catch(() => undefined)
  checkBuild?.(res.headers?.get('X-Nucleus-Build'), false)
  if (!res.ok) {
    const orgId = (payload as { orgId?: unknown }).orgId
    if ((res.status === 403 || res.status === 404) && typeof orgId === 'string') refusedListener?.(orgId)
    throw failed(res.status, body, name === 'org.SignIn')
  }
  const out = body as CommandResponse<T>
  if (out.session) setCsrfToken(out.session.csrfToken)
  return out
}

/**
 * Write a raw body (a file upload or JSON) with the CSRF token, and read the JSON
 * answer. Refusals are ApiErrors like a command's.
 */
export function postRaw<T>(path: string, body: Blob | string, contentType: string, signal?: AbortSignal, method: 'POST' | 'PUT' = 'POST'): Promise<T> {
  return trackWrite(() => sendRaw<T>(path, body, contentType, signal, method))
}

async function sendRaw<T>(path: string, body: Blob | string, contentType: string, signal?: AbortSignal, method: 'POST' | 'PUT' = 'POST'): Promise<T> {
  const observe = epochObserver()
  let res: Response
  const headers: Record<string, string> = { 'Content-Type': contentType || 'application/octet-stream', Accept: 'application/json', 'X-Tab-Id': tabId }
  prepareWrite(headers)
  try {
    res = await fetch(path, { method, credentials: 'same-origin', headers, body, signal })
  } catch (err) {
    if (err instanceof DOMException && err.name === 'AbortError') throw err
    throw new ApiError(0, 'unavailable', 'network error')
  }
  checkEpoch(res, observe)
  const out: unknown = await res.json().catch(() => undefined)
  checkBuild?.(res.headers?.get('X-Nucleus-Build'), false)
  if (!res.ok) throw failed(res.status, out)
  return out as T
}

/** Written by hand: a request, not a response. */
type S3Target = Omit<BackupS3, 'hasCredentials'> & { accessKey?: string; secretKey?: string }

export const getBackup = (signal?: AbortSignal) => getJSON<BackupState>('/api/backup', signal)
export const saveBackupS3 = (target: S3Target) =>
  postRaw<BackupState>('/api/backup/s3', JSON.stringify(target), 'application/json', undefined, 'PUT')
export const startBackup = (destination: BackupDestination) =>
  postRaw<BackupState>('/api/backup/runs', JSON.stringify({ destination }), 'application/json')

/** A new client-generated entity id (UUIDv7, AD-13). */
export const newId = () => uuidv7()

// ---- organizations ----------------------------------------------------------

export const getOrgs = (signal?: AbortSignal) => getJSON<OrgsJSON>('/api/v1/orgs', signal).then((r) => r.orgs)
export const getOrg = (id: string, signal?: AbortSignal) => getJSON<OrgDetail>(`/api/v1/orgs/${encodeURIComponent(id)}`, signal)

// ---- knowledge base ---------------------------------------------------------

const enc = encodeURIComponent

/** GET /api/v1/o/{orgId}/w/{wsId}/tree: folders and page metadata, no content. */
export const getTree = (orgId: string, wsId: string, signal?: AbortSignal) =>
  getJSON<TreeJSON>(`/api/v1/o/${enc(orgId)}/w/${enc(wsId)}/tree`, signal)

/** GET /api/v1/o/{orgId}/pages/{pageId}: metadata, content and both counters. */
export const getPage = (orgId: string, pageId: string, signal?: AbortSignal) =>
  getJSON<PageJSON>(`/api/v1/o/${enc(orgId)}/pages/${enc(pageId)}`, signal)

// ---- projects and issues ----------------------------------------------------

/** Priorities in words. */
export const PRIORITY_NAME: Record<Priority, string> = { none: 'No priority', low: 'Low', medium: 'Medium', high: 'High', urgent: 'Urgent' }

const page = (cursor?: string) => (cursor ? `?cursor=${enc(cursor)}` : '')

/** GET /api/v1/o/{orgId}/w/{wsId}/projects: one page of the workspace's projects. */
export const getProjects = (orgId: string, wsId: string, cursor?: string, signal?: AbortSignal) =>
  getJSON<ProjectListJSON>(`/api/v1/o/${enc(orgId)}/w/${enc(wsId)}/projects${page(cursor)}`, signal)

/** Filters, sort and group of a project's issue list (FR-47): repeated keys for lists, ids or names. */
export type IssueListParams = Record<string, string | string[] | undefined>

/**
 * GET /api/v1/o/{orgId}/projects/{projectId}/issues: one page of issues (newest
 * first unless sorted) with statuses and types, filtered by params.
 */
export const getIssues = (orgId: string, projectId: string, cursor?: string, signal?: AbortSignal, params: IssueListParams = {}) => {
  return getJSON<IssueListJSON>(`/api/v1/o/${enc(orgId)}/projects/${enc(projectId)}/issues${queryString({ cursor, ...params })}`, signal)
}

function queryString(params: IssueListParams): string {
  const q = new URLSearchParams()
  for (const [k, v] of Object.entries(params)) for (const x of Array.isArray(v) ? v : v ? [v] : []) q.append(k, x)
  const s = q.toString()
  return s ? `?${s}` : ''
}

/** GET …/projects/{projectId}/issues/overview: the counts of the view params ask for, and the place of its `issue` in its `layout`. */
export const getIssueOverview = (orgId: string, projectId: string, params: IssueListParams, signal?: AbortSignal) =>
  getJSON<IssueOverviewJSON>(`/api/v1/o/${enc(orgId)}/projects/${enc(projectId)}/issues/overview${queryString(params)}`, signal)

/** GET /api/v1/o/{orgId}/issue/{KEY}: one issue by key (case-insensitive) with its description. */
export const getIssueByKey = (orgId: string, key: string, signal?: AbortSignal) =>
  getJSON<IssueViewJSON>(`/api/v1/o/${enc(orgId)}/issue/${enc(key)}`, signal)

// ---- comments and custom attributes -------------------------------------------

/** GET …/issues/{issueId}/timeline?order=newest: one page of the issue's comments and activity from the end, newest first. */
export const getTimeline = (orgId: string, issueId: string, cursor?: string, signal?: AbortSignal) =>
  getJSON<TimelineJSON>(`/api/v1/o/${enc(orgId)}/issues/${enc(issueId)}/timeline?order=newest${cursor ? `&cursor=${enc(cursor)}` : ''}`, signal)

/** GET …/attributes: the organization's custom attributes, or a workspace's with the org's it inherits. */
export const getAttributes = (orgId: string, workspaceId?: string, signal?: AbortSignal) =>
  getJSON<AttributeListJSON>(`/api/v1/o/${enc(orgId)}/attributes${workspaceId ? `?workspaceId=${enc(workspaceId)}` : ''}`, signal)

// ---- links (story 8) --------------------------------------------------------

/** GET /api/v1/o/{orgId}/pages/{pageId}/backlinks: linked issues and pages, and the page's links out. */
export const getBacklinks = (orgId: string, pageId: string, signal?: AbortSignal) =>
  getJSON<BacklinksJSON>(`/api/v1/o/${enc(orgId)}/pages/${enc(pageId)}/backlinks`, signal)

/** GET /api/v1/o/{orgId}/issues/{issueId}/links: pages the issue links to and pages linking to it. */
export const getIssueLinks = (orgId: string, issueId: string, signal?: AbortSignal) =>
  getJSON<IssueLinksJSON>(`/api/v1/o/${enc(orgId)}/issues/${enc(issueId)}/links`, signal)

/** GET /api/v1/o/{orgId}/titles: the title index of every accessible page and issue (AD-24). */
export const getTitles = (orgId: string, signal?: AbortSignal) => getJSON<TitlesJSON>(`/api/v1/o/${enc(orgId)}/titles`, signal)

// ---- access tokens (story 10) -----------------------------------------------

/** GET /api/v1/tokens: one page of the signed-in user's tokens, newest first. */
export const getTokens = (cursor?: string, signal?: AbortSignal) => getJSON<TokenListJSON>(`/api/v1/tokens${page(cursor)}`, signal)

// ---- versions (story 9) -----------------------------------------------------

/** GET …/{pages|issues}/{id}/versions: one page of the item's versions, newest first. */
export const getVersions = (orgId: string, kind: VersionItemKind, id: string, cursor?: string, signal?: AbortSignal) =>
  getJSON<VersionListJSON>(`/api/v1/o/${enc(orgId)}/${kind}s/${enc(id)}/versions${page(cursor)}`, signal)

/** GET …/{pages|issues}/{id}/versions/{versionId}: one version's snapshot, for preview. */
export const getVersion = (orgId: string, kind: VersionItemKind, id: string, versionId: string, signal?: AbortSignal) =>
  getJSON<VersionPreviewJSON>(`/api/v1/o/${enc(orgId)}/${kind}s/${enc(id)}/versions/${enc(versionId)}`, signal)

// ---- accounts and grants ----------------------------------------------------

/** GET /api/v1/orgs/{orgId}/access: what the signed-in user may do there. */
export const getAccess = (orgId: string, signal?: AbortSignal) => getJSON<AccessJSON>(`/api/v1/orgs/${enc(orgId)}/access`, signal)

/** GET /api/v1/orgs/{orgId}/members: grants on a resource and those it inherits. */
export const getMembers = (orgId: string, kind: ResourceKind, id: string, signal?: AbortSignal) =>
  getJSON<MembersJSON>(`/api/v1/orgs/${enc(orgId)}/members?kind=${enc(kind)}&id=${enc(id)}`, signal).then((r) => r.members)

/** GET /api/v1/users: every account for root; for another admin, the people in what they administer and those they added. */
export const getUsers = (signal?: AbortSignal) => getJSON<UsersJSON>('/api/v1/users', signal).then((r) => r.users)

// ---- activity (FR-70) ---------------------------------------------------------

/** The feed's filters; an absent field does not filter. since and until are RFC 3339. */
export type ActivityFilter = {
  actorId?: string
  actorKind?: 'user' | 'agent'
  client?: string
  action?: ActivityAction
  itemKind?: ActivityItemKind
  projectId?: string
  folderId?: string
  since?: string
  until?: string
}

/** GET …/w/{wsId}/activity: one page of the workspace's activity, newest first. */
export const getActivity = (orgId: string, wsId: string, f: ActivityFilter, cursor?: string, signal?: AbortSignal) => {
  const q = new URLSearchParams()
  for (const [k, v] of Object.entries(f)) if (v) q.set(k, v)
  if (cursor) q.set('cursor', cursor)
  const s = q.toString()
  return getJSON<ActivityListJSON>(`/api/v1/o/${enc(orgId)}/w/${enc(wsId)}/activity${s ? `?${s}` : ''}`, signal)
}
