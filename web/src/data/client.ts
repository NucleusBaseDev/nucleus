// The only module that talks to the server (AD-16). Components never call
// fetch; they use the queries and commands exported from web/src/data.

import { trackWrite } from './build'
import { v7 as uuidv7 } from 'uuid'
import { canWrite, dataEpoch, epochHeader, epochObserver } from './epoch'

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

export type Health = { status: string }

export const health = (signal?: AbortSignal) => getJSON<Health>('/healthz', signal)

// ---- session ----------------------------------------------------------------

/**
 * managesUsers: root, or an admin of any resource, who may add users (FR-8).
 * createsOrgs: root, or a holder of the create-organization permission (FR-11).
 */
export type SessionUser = { id: string; username: string; root: boolean; managesUsers?: boolean; createsOrgs?: boolean }

/** GET /api/v1/session: whether root setup is pending, and who is signed in. */
export type Session = { setupRequired: boolean; user?: SessionUser; csrfToken?: string }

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

type S3Target = { endpoint: string; region: string; bucket: string; prefix?: string }
export type BackupDestination = 'local' | 's3'
export type BackupState = {
  s3?: S3Target & { hasCredentials: boolean }
  s3Error?: string
  run?: { destination: BackupDestination; status: 'running' | 'completed' | 'failed'; setName?: string; error?: string }
}

export const getBackup = (signal?: AbortSignal) => getJSON<BackupState>('/api/backup', signal)
export const saveBackupS3 = (target: S3Target & { accessKey?: string; secretKey?: string }) =>
  postRaw<BackupState>('/api/backup/s3', JSON.stringify(target), 'application/json', undefined, 'PUT')
export const startBackup = (destination: BackupDestination) =>
  postRaw<BackupState>('/api/backup/runs', JSON.stringify({ destination }), 'application/json')

/** A new client-generated entity id (UUIDv7, AD-13). */
export const newId = () => uuidv7()

// ---- organizations ----------------------------------------------------------

export type OrgSummary = { id: string; name: string }
export type Workspace = { id: string; name: string; kbEnabled: boolean; kbId: string; homeFolderId: string }
export type OrgDetail = { id: string; name: string; mode?: 'solo' | 'team'; workspaces: Workspace[] }

export const getOrgs = (signal?: AbortSignal) => getJSON<{ orgs: OrgSummary[] }>('/api/v1/orgs', signal).then((r) => r.orgs)
export const getOrg = (id: string, signal?: AbortSignal) => getJSON<OrgDetail>(`/api/v1/orgs/${encodeURIComponent(id)}`, signal)

// ---- knowledge base ---------------------------------------------------------

/** A folder's or page's own tag: AI, Non-AI or none. */
export type Tag = '' | 'ai' | 'non_ai'

export type FolderJSON = {
  id: string
  workspaceId: string
  parentId: string | null
  name: string
  isHome: boolean
  /** What the folder holds; '' for none. */
  purpose: string
  tag: Tag
  revision: number
  createdBy: string
  createdAt: string
  updatedAt: string
}

export type PageMetaJSON = {
  id: string
  workspaceId: string
  folderId: string
  name: string
  tag: Tag
  /** Offered as a template when a page is created in the workspace (FR-36). */
  isTemplate: boolean
  revision: number
  contentRevision: number
  createdBy: string
  createdAt: string
  updatedAt: string
}

export type TreeJSON = { workspaceId: string; homeFolderId: string; folders: FolderJSON[]; pages: PageMetaJSON[] }
export type PageJSON = PageMetaJSON & { content: unknown }

const enc = encodeURIComponent

/** GET /api/v1/o/{orgId}/w/{wsId}/tree: folders and page metadata, no content. */
export const getTree = (orgId: string, wsId: string, signal?: AbortSignal) =>
  getJSON<TreeJSON>(`/api/v1/o/${enc(orgId)}/w/${enc(wsId)}/tree`, signal)

/** GET /api/v1/o/{orgId}/pages/{pageId}: metadata, content and both counters. */
export const getPage = (orgId: string, pageId: string, signal?: AbortSignal) =>
  getJSON<PageJSON>(`/api/v1/o/${enc(orgId)}/pages/${enc(pageId)}`, signal)

// ---- projects and issues ----------------------------------------------------

export type StatusCategory = 'backlog' | 'unstarted' | 'started' | 'done'

export type StatusJSON = { id: string; projectId: string; name: string; category: StatusCategory; rank: string }
export type IssueTypeJSON = { id: string; projectId: string; name: string; rank: string }

export type ProjectJSON = {
  id: string
  workspaceId: string
  name: string
  keyPrefix: string
  revision: number
  createdBy: string
  createdAt: string
  updatedAt: string
  openCount: number
}

/** An issue's priority (BEN-20), lowest first. */
export const PRIORITIES = ['none', 'low', 'medium', 'high', 'urgent'] as const
export type Priority = (typeof PRIORITIES)[number]
/** Priorities in words. */
export const PRIORITY_NAME: Record<Priority, string> = { none: 'No priority', low: 'Low', medium: 'Medium', high: 'High', urgent: 'Urgent' }

export type IssueJSON = {
  id: string
  projectId: string
  number: number
  key: string
  title: string
  statusId: string
  typeId: string
  priority: Priority
  /** The assignee's user id, '' when unassigned (BEN-40). */
  assigneeId: string
  /** The assignee's username, on reads only. */
  assigneeName?: string
  /** The project labels the issue carries, by label name (BEN-41). */
  labelIds: string[]
  /** A calendar date YYYY-MM-DD, '' when none (BEN-42). */
  dueDate: string
  /** The parent issue's id, '' for a top-level issue (BEN-43). */
  parentId?: string
  /** Custom attribute values by attribute name (BEN-46): text, a number, an option, a date or a user id. */
  custom?: Record<string, unknown>
  revision: number
  contentRevision: number
  createdBy: string
  createdAt: string
  updatedAt: string
  statusChangedAt: string | null
  doneAt: string | null
}

export type IssueDetailJSON = IssueJSON & { description: unknown }

export type ProjectListJSON = { projects: ProjectJSON[]; nextCursor?: string }
/** One of a project's labels (FR-45): a name and one of eight DESIGN.md colours. */
export type LabelColor = 'jade' | 'amber' | 'violet' | 'sky' | 'rose' | 'moss' | 'slate' | 'red'
export const LABEL_COLORS: LabelColor[] = ['jade', 'amber', 'violet', 'sky', 'rose', 'moss', 'slate', 'red']
export type LabelJSON = { id: string; projectId: string; name: string; color: LabelColor }
/** Someone an issue of the project may be assigned to (BEN-40). */
export type ProjectMemberJSON = { userId: string; username: string }
/** The issues of a filtered list with one value of the grouped field ('' for no assignee or no label), over the whole list (FR-47). */
export type GroupCountJSON = { value: string; count: number }
/** A custom attribute's type (BEN-46). */
export type AttributeType = 'text' | 'number' | 'select' | 'date' | 'user'
export const ATTRIBUTE_TYPES: AttributeType[] = ['text', 'number', 'select', 'date', 'user']
/** A custom issue attribute, defined for every project of the organization or of one workspace (FR-49). */
export type AttributeDefJSON = { id: string; level: 'org' | 'workspace'; scopeId: string; name: string; type: AttributeType; options: string[]; createdBy: string; createdAt: string }
/** A level's custom attributes: `used` of the `limit` that may apply to one project. */
export type AttributeListJSON = { attributes: AttributeDefJSON[]; used: number; limit: number }
export type IssueListJSON = {
  project: ProjectJSON; statuses: StatusJSON[]; types: IssueTypeJSON[]; labels?: LabelJSON[]; members?: ProjectMemberJSON[]; attributes?: AttributeDefJSON[]
  issues: IssueJSON[]; groups?: GroupCountJSON[]; nextCursor?: string
}
/** A parent or sub-issue as the issue view lists it (BEN-43). */
export type IssueBriefJSON = { id: string; key: string; title: string; statusId: string }
export type IssueViewJSON = {
  issue: IssueDetailJSON; project: ProjectJSON; statuses: StatusJSON[]; types: IssueTypeJSON[]; labels?: LabelJSON[]; members?: ProjectMemberJSON[]
  attributes?: AttributeDefJSON[]; parent?: IssueBriefJSON | null; subIssues?: IssueBriefJSON[]
}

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
  const q = new URLSearchParams()
  if (cursor) q.set('cursor', cursor)
  for (const [k, v] of Object.entries(params)) for (const x of Array.isArray(v) ? v : v ? [v] : []) q.append(k, x)
  const s = q.toString()
  return getJSON<IssueListJSON>(`/api/v1/o/${enc(orgId)}/projects/${enc(projectId)}/issues${s ? `?${s}` : ''}`, signal)
}

/** GET /api/v1/o/{orgId}/issue/{KEY}: one issue by key (case-insensitive) with its description. */
export const getIssueByKey = (orgId: string, key: string, signal?: AbortSignal) =>
  getJSON<IssueViewJSON>(`/api/v1/o/${enc(orgId)}/issue/${enc(key)}`, signal)

// ---- comments and custom attributes (BEN-46) ----------------------------------

/** One entry of an issue's timeline: a comment, or an activity event about the issue (FR-48). */
export type TimelineEntryJSON = {
  kind: 'comment' | 'event'
  id: string
  at: string
  actorId: string
  /** "User (Client)" for an agent. */
  actorLabel: string
  actorKind: 'user' | 'agent'
  client?: string
  /** A comment's document tree, and whether the reader may trash it. */
  body?: unknown
  canTrash?: boolean
  /** An event's command, action and changed fields. */
  command?: string
  action?: 'create' | 'update' | 'trash'
  changedFields?: string[]
}
export type TimelineJSON = { issueId: string; entries: TimelineEntryJSON[]; nextCursor?: string }
/** issues.AddComment's result: the comment, and the issue's revision after it. */
export type CommentAddedJSON = TimelineEntryJSON & { issueRevision: number }
export type CommentTrashedJSON = { commentId: string; issueId: string; trashUnitId: string; issueRevision: number }

/** GET …/issues/{issueId}/timeline?order=newest: one page of the issue's comments and activity from the end, newest first. */
export const getTimeline = (orgId: string, issueId: string, cursor?: string, signal?: AbortSignal) =>
  getJSON<TimelineJSON>(`/api/v1/o/${enc(orgId)}/issues/${enc(issueId)}/timeline?order=newest${cursor ? `&cursor=${enc(cursor)}` : ''}`, signal)

/** GET …/attributes: the organization's custom attributes, or a workspace's with the org's it inherits. */
export const getAttributes = (orgId: string, workspaceId?: string, signal?: AbortSignal) =>
  getJSON<AttributeListJSON>(`/api/v1/o/${enc(orgId)}/attributes${workspaceId ? `?workspaceId=${enc(workspaceId)}` : ''}`, signal)

// ---- links (story 8) --------------------------------------------------------

/** A page as link lists and the title index show it; `path` is "{workspace} / {folders…}". */
export type PageSummaryJSON = { id: string; name: string; path: string; workspaceId: string; folderId: string }
export type StatusSummaryJSON = { id: string; name: string; category: StatusCategory }
export type IssueSummaryJSON = { id: string; key: string; title: string; projectId: string; projectName: string; status: StatusSummaryJSON }
export type LinkOrigin = 'content' | 'explicit'

export type BacklinksJSON = {
  pageId: string
  issues: (IssueSummaryJSON & { linkedAt: string; origin: LinkOrigin })[]
  pages: (PageSummaryJSON & { linkedAt: string })[]
  linksOut: { kind: 'page' | 'issue'; page?: PageSummaryJSON; issue?: IssueSummaryJSON; targetBlockId?: string; linkedAt: string }[]
  /** A list stopped at the server's cap (1,000). */
  truncated?: boolean
}

export type LinkedPageJSON = PageSummaryJSON & { linkedAt: string; content: boolean; explicit: boolean; linkId?: string }
/** A typed link's stored type (BEN-44). */
export type LinkType = 'blocks' | 'duplicates' | 'relates'
/** A typed link as this issue sees it: `type` reads from this issue ("is blocked by"); `outgoing` when it is the stored source. */
export type TypedLinkJSON = { linkId: string; type: string; linkType: LinkType; outgoing: boolean; issue: IssueSummaryJSON; linkedAt: string }
export type IssueLinksJSON = { issueId: string; outgoing: LinkedPageJSON[]; incoming: LinkedPageJSON[]; typed?: TypedLinkJSON[]; truncated?: boolean; typedTruncated?: boolean }

export type IssueTitleJSON = { id: string; key: string; title: string; statusCategory: StatusCategory; statusName: string; projectId: string }
export type ProjectSummaryJSON = { id: string; name: string; keyPrefix: string; workspaceId: string }
export type TitlesJSON = { pages: PageSummaryJSON[]; issues: IssueTitleJSON[]; projects: ProjectSummaryJSON[] }

export type LinkJSON = {
  id: string
  origin: LinkOrigin
  sourceKind: 'page' | 'issue'
  sourceId: string
  targetKind: 'page' | 'issue'
  targetId: string
  createdBy: string
  createdAt: string
}

/** GET /api/v1/o/{orgId}/pages/{pageId}/backlinks: linked issues and pages, and the page's links out. */
export const getBacklinks = (orgId: string, pageId: string, signal?: AbortSignal) =>
  getJSON<BacklinksJSON>(`/api/v1/o/${enc(orgId)}/pages/${enc(pageId)}/backlinks`, signal)

/** GET /api/v1/o/{orgId}/issues/{issueId}/links: pages the issue links to and pages linking to it. */
export const getIssueLinks = (orgId: string, issueId: string, signal?: AbortSignal) =>
  getJSON<IssueLinksJSON>(`/api/v1/o/${enc(orgId)}/issues/${enc(issueId)}/links`, signal)

/** GET /api/v1/o/{orgId}/titles: the title index of every accessible page and issue (AD-24). */
export const getTitles = (orgId: string, signal?: AbortSignal) => getJSON<TitlesJSON>(`/api/v1/o/${enc(orgId)}/titles`, signal)

// ---- access tokens (story 10) -----------------------------------------------

/** An access token as listed to its owner: never the secret. */
export type TokenJSON = {
  id: string
  name: string
  /** The first characters after "nuc_". */
  prefixHint: string
  createdAt: string
  lastUsedAt: string | null
  revokedAt: string | null
}

export type TokenListJSON = { tokens: TokenJSON[]; activeCount: number; nextCursor?: string }

/** GET /api/v1/tokens: one page of the signed-in user's tokens, newest first. */
export const getTokens = (cursor?: string, signal?: AbortSignal) => getJSON<TokenListJSON>(`/api/v1/tokens${page(cursor)}`, signal)

// ---- versions (story 9) -----------------------------------------------------

export type VersionItemKind = 'page' | 'issue'
export type VersionKind = 'save' | 'agent' | 'pre_write' | 'kept_unsaved' | 'restore'

export type VersionJSON = {
  id: string
  itemKind: VersionItemKind
  itemId: string
  number: number
  kind: VersionKind
  authorLabel: string
  revision: number
  contentRevision: number
  createdAt: string
}

export type VersionListJSON = { versions: VersionJSON[]; nextCursor?: string }
export type VersionPreviewJSON = VersionJSON & { tree: unknown; attributes: Record<string, unknown> }

/** history.SaveVersion and history.KeepAsVersion results. */
export type SavedJSON = { version: VersionJSON; details?: { unchanged?: boolean }; latestBy?: string }
/** history.RestoreVersion's result: the restore version and the fields it could not put back. */
export type RestoredJSON = { version: VersionJSON; skipped: { field: string; code: ErrorCode; reason?: string }[]; details?: { unchanged?: boolean } }

/** GET …/{pages|issues}/{id}/versions: one page of the item's versions, newest first. */
export const getVersions = (orgId: string, kind: VersionItemKind, id: string, cursor?: string, signal?: AbortSignal) =>
  getJSON<VersionListJSON>(`/api/v1/o/${enc(orgId)}/${kind}s/${enc(id)}/versions${page(cursor)}`, signal)

/** GET …/{pages|issues}/{id}/versions/{versionId}: one version's snapshot, for preview. */
export const getVersion = (orgId: string, kind: VersionItemKind, id: string, versionId: string, signal?: AbortSignal) =>
  getJSON<VersionPreviewJSON>(`/api/v1/o/${enc(orgId)}/${kind}s/${enc(id)}/versions/${enc(versionId)}`, signal)

// ---- accounts and grants ----------------------------------------------------

export type Role = 'none' | 'read_only' | 'editor' | 'admin'
export type ResourceKind = 'org' | 'workspace' | 'project' | 'kb'
export type AccessGrantJSON = { resourceKind: ResourceKind; resourceId: string; role: Role }
/** The signed-in user's role on an organization and their grants inside it. */
export type AccessJSON = { role: Role; grants: AccessGrantJSON[] }
export type MemberJSON = { userId: string; username: string; resourceKind: ResourceKind; resourceId: string; role: Role; inherited?: boolean }
/** createsOrgs: holds the create-organization permission; canReset: the server would accept a password reset from you. */
export type UserJSON = {
  id: string
  username: string
  root?: boolean
  you?: boolean
  deactivated?: boolean
  noAccess?: boolean
  createsOrgs?: boolean
  canReset?: boolean
  createdAt: string
}

/** GET /api/v1/orgs/{orgId}/access: what the signed-in user may do there. */
export const getAccess = (orgId: string, signal?: AbortSignal) => getJSON<AccessJSON>(`/api/v1/orgs/${enc(orgId)}/access`, signal)

/** GET /api/v1/orgs/{orgId}/members: grants on a resource and those it inherits. */
export const getMembers = (orgId: string, kind: ResourceKind, id: string, signal?: AbortSignal) =>
  getJSON<{ members: MemberJSON[] }>(`/api/v1/orgs/${enc(orgId)}/members?kind=${enc(kind)}&id=${enc(id)}`, signal).then((r) => r.members)

/** GET /api/v1/users: every account for root; for another admin, the people in what they administer and those they added. */
export const getUsers = (signal?: AbortSignal) => getJSON<{ users: UserJSON[] }>('/api/v1/users', signal).then((r) => r.users)

// ---- activity (FR-70) ---------------------------------------------------------

export type ActivityAction = 'create' | 'update' | 'trash'
export type ActivityItemKind = 'page' | 'folder' | 'issue' | 'project'

export type ActivityEntryJSON = {
  id: string
  commandId: string
  command: string
  action: ActivityAction
  actorId: string
  actorLabel: string
  actorKind: 'user' | 'agent'
  client?: string
  itemKind: ActivityItemKind
  itemId: string
  itemName: string
  itemKey?: string
  itemLive: boolean
  projectId?: string
  folderId?: string
  changedFields: string[]
  versionId?: string
  versionExpired?: boolean
  canRevert: boolean
  /** The version Revert restores (the state before this entry), when canRevert. */
  revertVersionId?: string
  createdAt: string
  updatedAt: string
}

export type ActivityListJSON = { entries: ActivityEntryJSON[]; nextCursor?: string }

/** The feed's filters; an absent field does not filter. since and until are RFC 3339. */
export type ActivityFilter = {
  actorId?: string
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
