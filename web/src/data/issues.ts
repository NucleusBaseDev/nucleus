// Projects and issues in the AD-16 data layer: rows cached once each
// (`project`, `issueRow`, `issueDetail`), lists as ids only
// (`projects(workspace)`, `issueList(project, view)`), and every write
// through the one command queue: optimistic quick-add with a pending key,
// failed-create rows, field changes that snap back when refused, and
// base-checked description writes coalesced like page content.

import { queryOptions, type QueryClient } from '@tanstack/react-query'
import type { Doc } from '../editor/schema/model'
import type { IssueReorderedJSON, ItemTrashed, ProjectWrittenJSON } from './api.gen'
import {
  ApiError,
  command,
  getIssueByKey,
  getIssues,
  getProjects,
  newId,
  type IssueBriefJSON,
  type IssueJSON,
  type Priority,
  type SavedJSON,
  type IssueTypeJSON,
  type LabelJSON,
  type ProjectMemberJSON,
  type ProjectJSON,
  type GroupCountJSON,
  type StatusJSON,
  type AttributeDefJSON,
} from './client'
import type { HistoryData } from './history'
import { LIMIT_COPY, MAX_NAME_LENGTH, nameLength, trimName } from './names'
import type { Outbox, OutboxEntry } from './outbox'
import { boundedStorage, type CommandQueue } from './queue'
import { rankAbove, rankBetween } from './rank'
import { DEFAULT_VIEW, localDate, orderStatuses, orderTypes, viewKey, viewParams, type ListView } from './issueView'

export { CATEGORY_ORDER, orderStatuses, orderTypes } from './issueView'

// ---- rows and keys ----------------------------------------------------------

/** The issue fields a field command changes. */
export type IssueField = 'status' | 'type' | 'priority' | 'title' | 'assignee' | 'labels' | 'dueDate' | 'parent' | 'custom' | 'rank'

type RowState = { pending?: boolean; failed?: string; commandId?: string }

/** Fields a row this tab created does not have until the server answers. */
type Unset = 'createdBy' | 'createdAt' | 'statusChangedAt' | 'doneAt' | 'assigneeId' | 'labelIds' | 'dueDate' | 'parentId' | 'custom' | 'rank'
/** An issue row. A create the server has not confirmed has no key yet (number 0). */
export type IssueRow = Omit<IssueJSON, Unset | 'key'> & Partial<Pick<IssueJSON, Unset>> & { key: string | null } & RowState

/** A project row; statuses, types, labels, members and the custom attributes that apply arrive with the project's issue list and issue view. */
export type ProjectRow = ProjectJSON & { statuses?: StatusJSON[]; types?: IssueTypeJSON[]; labels?: LabelJSON[]; members?: ProjectMemberJSON[]; attributes?: AttributeDefJSON[] }

/** An issue's description as this tab has it, and the last content_revision acknowledged for it. */
export type IssueDetail = { description: Doc; contentRevision: number }

/** A list holds ordered ids only (AD-16), with the server's counts per group of its whole filtered list (FR-47). */
export type IdList = { ids: string[]; loaded?: boolean; pagesLoaded?: number; nextCursor?: string; loadingMore?: boolean; loadError?: string; groups?: GroupCountJSON[] }

/** What the issue view read says about an issue: its ids, and its parent and live sub-issues as the server knows them (BEN-43). */
export type IssueRef = { id: string; projectId: string; parent?: IssueBriefJSON | null; subIssues?: IssueBriefJSON[] }

export const issuesKeys = {
  all: (orgId: string) => ['issues', orgId] as const,
  projects: (orgId: string, wsId: string) => ['issues', orgId, 'projects', wsId] as const,
  project: (orgId: string, id: string) => ['issues', orgId, 'project', id] as const,
  issueRow: (orgId: string, id: string) => ['issues', orgId, 'issueRow', id] as const,
  issueDetail: (orgId: string, id: string) => ['issues', orgId, 'issueDetail', id] as const,
  issueList: (orgId: string, projectId: string, view = 'all') => ['issues', orgId, 'issueList', projectId, view] as const,
  issueKey: (orgId: string, key: string) => ['issues', orgId, 'issueKey', key.toUpperCase()] as const,
}

export const EMPTY_DOC: Doc = { schemaVersion: 1, content: [] }

/** The status a new issue gets: the first unstarted one. */
export function defaultStatus(statuses: StatusJSON[]): StatusJSON | undefined {
  return orderStatuses(statuses).find((s) => s.category === 'unstarted') ?? orderStatuses(statuses)[0]
}

/** A key prefix: 2–10 characters of A–Z and 0–9, starting with a letter. */
export function prefixProblem(prefix: string): string | null {
  if (prefix.length < 2) return 'Use at least 2 characters.'
  if (prefix.length > 10) return 'Use at most 10 characters.'
  if (!/^[A-Z]/.test(prefix)) return 'Start with a letter.'
  if (!/^[A-Z][A-Z0-9]*$/.test(prefix)) return 'Use only letters A–Z and digits.'
  return null
}

/** A key prefix suggested from a project name ("Build" → BLD, "Home Lab" → HL). */
export function suggestPrefix(name: string): string {
  const words = name
    .normalize('NFKD')
    .replace(/[̀-ͯ]/g, '')
    .toUpperCase()
    .split(/[^A-Z0-9]+/)
    .filter(Boolean)
  if (!words.length) return ''
  let out: string
  if (words.length === 1) {
    const w = words[0]
    const rest = [...w.slice(1)].filter((c) => !'AEIOU'.includes(c))
    out = (w[0] + rest.join('')).slice(0, 3)
    if (out.length < 3) out = w.slice(0, 3)
  } else {
    out = words
      .map((w) => w[0])
      .join('')
      .slice(0, 4)
  }
  out = out.replace(/^[0-9]+/, '')
  if (out.length < 2) out = (out + words.join('').replace(/^[0-9]+/, '')).slice(0, 3)
  return out.slice(0, 10)
}

/** Issue titles: trimmed, 1–50 characters, no control characters. */
export function titleProblem(title: string): string | null {
  const t = trimName(title)
  const n = nameLength(title)
  if (n === 0) return 'Give it a title.'
  if (n > MAX_NAME_LENGTH) return LIMIT_COPY.title
  if (/\p{Cc}/u.test(t)) return 'Titles can’t contain line breaks or control characters.'
  return null
}

/** UI copy for content refused because one HTML block is over the server's cap (doc.MaxHTMLBlockBytes). */
export const HTML_BLOCK_TOO_LARGE = 'An HTML block can hold up to 512 KB. Shorten it to save.'

/** UI copy for a refused issues command, keyed by code and reason (Conventions: Copy). */
export function issuesErrorCopy(err: { code: string; details?: Record<string, unknown> }): string {
  const reason = err.details?.reason
  switch (err.code) {
    case 'conflict':
      if (reason === 'prefix_taken') return 'That key prefix is already used in this organization.'
      return 'That change conflicts with the project.'
    case 'validation':
      if (reason === 'status') return 'That status isn’t one of this project’s.'
      if (reason === 'type') return 'That type isn’t one of this project’s.'
      if (reason === 'priority') return 'That priority isn’t valid.'
      if (reason === 'assignee') return 'That person isn’t a member of this project.'
      if (reason === 'label' || reason === 'labels') return 'That label isn’t one of this project’s.'
      if (reason === 'due_date') return 'Use a real date.'
      if (reason === 'cycle') return 'An issue can’t be the parent of itself or of an issue above it.'
      if (reason === 'parent_project') return 'The parent must be an issue of this project.'
      if (reason === 'sub_issues') return 'This issue has sub-issues: choose what happens to them.'
      if (reason === 'attribute_value') return attributeValueCopy(err.details?.type)
      if (reason === 'attribute') return 'That attribute no longer applies here.'
      if (reason === 'place') return 'That place isn’t there any more. Try again.'
      if (reason === 'prefix_invalid') return 'Use 2–10 letters A–Z and digits, starting with a letter.'
      if (typeof reason === 'string' && reason.startsWith('title_')) return 'Titles need 1–50 characters.'
      if (typeof reason === 'string' && reason.startsWith('name_')) return 'Names need 1–200 characters.'
      if (reason === 'content') return 'This description has content that can’t be saved.'
      return 'That change isn’t valid.'
    case 'not_found':
      if (reason === 'parent') return 'That parent issue isn’t there any more.'
      if (reason === 'place') return 'That place isn’t there any more. Try again.'
      return 'Not found or no access.'
    case 'forbidden':
      if (reason === 'sub_issues') return 'Some sub-issues were created by someone else: only an admin can trash them with it.'
      if (reason === 'created_by') return 'Someone else created this issue: only an admin can move it to the trash.'
      return 'You don’t have access to change this.'
    case 'too_large':
      if (reason === 'html_block') return HTML_BLOCK_TOO_LARGE
      return 'This description is too large to save.'
    default:
      return 'Couldn’t save. Try again.'
  }
}

/** UI copy for a custom attribute value of the type that the server refused. */
function attributeValueCopy(type: unknown): string {
  switch (type) {
    case 'number':
      return 'Use a number.'
    case 'select':
      return 'Choose one of its options.'
    case 'date':
      return 'Use a real date.'
    case 'user':
      return 'That person isn’t a member of this project.'
    default:
      return 'Use up to 500 characters.'
  }
}

// ---- events and local state -------------------------------------------------

export type IssuesEvent =
  | { kind: 'created'; orgId: string; id: string; key: string; title: string }
  | { kind: 'rejected'; orgId: string; id: string; title: string; message: string; create: boolean; field?: IssueField; attribute?: string }

/** A description write refused as stale: autosave is paused until Reload; the local tree is kept as a version (see kb Stale). */
export type StaleDescription = { latest: Doc; latestRevision: number; local: Doc; clean?: boolean; baseRevision?: number; kept?: number; latestBy?: string; keepFailed?: boolean; persisting?: boolean }

/** Conflicts of issue descriptions share the outbox's conflict store under this prefix. */
export const ISSUE_CONFLICT = 'issue:'

/** Where an issue goes in the project's order by hand: below `after`, above `before`, or between the two (ids). */
export type Neighbours = { after?: string; before?: string }

type CreateProjectP = { orgId: string; projectId: string; workspaceId: string; name: string; keyPrefix: string }
type CreateIssueP = { orgId: string; issueId: string; projectId: string; title: string; parent?: string; today?: boolean }
type SetStatusP = { orgId: string; issueId: string; statusId: string }
type SetTypeP = { orgId: string; issueId: string; typeId: string }
type SetPriorityP = { orgId: string; issueId: string; priority: Priority }
type SetTitleP = { orgId: string; issueId: string; title: string }
type SetAssigneeP = { orgId: string; issueId: string; assigneeId: string }
type ChangeLabelsP = { orgId: string; issueId: string; add: string[]; remove: string[] }
type SetDueDateP = { orgId: string; issueId: string; dueDate: string }
type SetParentP = { orgId: string; issueId: string; parentId: string }
type ReorderP = { orgId: string; issueId: string } & Neighbours
type SetAttributeP = { orgId: string; issueId: string; attribute: string; value: string | number | null }
type DescriptionP = { orgId: string; issueId: string; content: Doc }

// ---- the data layer ---------------------------------------------------------

export class IssuesData {
  private readonly qc: QueryClient
  private readonly queue: CommandQueue
  private readonly outbox: Outbox
  private acked = new Map<string, number>()
  private stale = new Map<string, StaleDescription>()
  private liveReads = new Set<string>()
  /** Keys of parents the server named, by issue id; a key never changes. */
  private parentKeys = new Map<string, string>()
  private editorSnapshots = new Map<string, () => Doc | undefined>()
  private saveErrors = new Map<string, string>()
  private savedAt = new Map<string, number>()
  private keptNotice = new Map<string, number>()
  // A newer description a read brought while this tab already held one: offered, never slipped under an editor.
  private incoming = new Map<string, IssueDetail>()
  private projectWaiters = new Map<string, { resolve: (p: ProjectRow) => void; reject: (e: ApiError) => void }>()
  private pageLoads = new Map<string, Promise<void>>()
  private listeners = new Set<() => void>()
  private eventListeners = new Set<(e: IssuesEvent) => void>()
  private version = 0

  private readonly history: HistoryData | undefined
  private userId: string | undefined
  private session = 0

  constructor(qc: QueryClient, queue: CommandQueue, outbox: Outbox, history?: HistoryData) {
    this.qc = qc
    this.queue = queue
    this.outbox = outbox
    this.history = history
    this.registerHandlers()
  }

  /** Protect pending writes if the editor's tab is closing. */
  protectPending(issueId: string): boolean {
    return this.queue.protectTarget(issueId)
  }

  // ---- subscriptions ----------------------------------------------------------

  subscribe(fn: () => void) {
    this.listeners.add(fn)
    return () => {
      this.listeners.delete(fn)
    }
  }
  snapshot() {
    return this.version
  }
  private notify() {
    this.version++
    for (const l of this.listeners) l()
  }
  onEvent(fn: (e: IssuesEvent) => void) {
    this.eventListeners.add(fn)
    return () => {
      this.eventListeners.delete(fn)
    }
  }
  private emit(e: IssuesEvent) {
    for (const l of this.eventListeners) l(e)
  }

  // ---- lifecycle --------------------------------------------------------------

  /** Brings back the user's unresolved stale descriptions. */
  async load(userId: string) {
    if (this.userId !== userId) this.session++
    this.userId = userId
    const session = this.session
    try {
      await this.queue.waitConflictWrites()
      const conflicts = await boundedStorage(this.outbox.conflicts())
      if (this.session !== session || this.userId !== userId) return
      for (const c of conflicts) {
        if (c.userId !== userId || !c.pageId.startsWith(ISSUE_CONFLICT)) continue
        const id = c.pageId.slice(ISSUE_CONFLICT.length)
        if (this.stale.has(id)) continue
        if (c.kept) this.keptNotice.set(id, c.kept)
        else this.stale.set(id, { latest: c.latest as Doc, latestRevision: c.latestRevision, local: c.local as Doc, ...(c.baseRevision !== undefined ? { baseRevision: c.baseRevision } : {}) })
      }
      this.queue.setExternalStorageError('issue-conflicts', false)
    } catch {
      if (this.session === session && this.userId === userId) this.queue.setExternalStorageError('issue-conflicts', true)
    }
    this.notify()
  }

  /** Sign-out: every local issues state goes (the queue and outbox are cleared by the caller). */
  clear() {
    this.userId = undefined
    this.session++
    this.liveReads.clear()
    this.parentKeys.clear()
    this.editorSnapshots.clear()
    this.acked.clear()
    this.stale.clear()
    this.saveErrors.clear()
    this.savedAt.clear()
    this.keptNotice.clear()
    this.incoming.clear()
    for (const w of this.projectWaiters.values()) w.reject(new ApiError(0, 'unavailable', 'signed out'))
    this.projectWaiters.clear()
    this.notify()
  }

  // ---- cache helpers ----------------------------------------------------------

  issue(orgId: string, id: string) {
    return this.qc.getQueryData<IssueRow>(issuesKeys.issueRow(orgId, id))
  }
  /** The key of an issue's parent, cached as a row or only named by a list; undefined when there is none, or none is known. */
  parentKey(orgId: string, issue: IssueRow): string | undefined {
    if (!issue.parentId) return undefined
    return this.issue(orgId, issue.parentId)?.key ?? this.parentKeys.get(issue.parentId)
  }
  /** Parents the server names beside its rows, which may not be cached themselves. */
  private noteParents(parents: IssueBriefJSON[] | undefined) {
    for (const p of parents ?? []) this.parentKeys.set(p.id, p.key)
  }
  project(orgId: string, id: string) {
    return this.qc.getQueryData<ProjectRow>(issuesKeys.project(orgId, id))
  }
  /**
   * Open issues of a project: derived from the cached rows (not failed, not
   * in a done-category status) once its list is loaded, so creates and
   * status changes count at once and never twice; else the server's count.
   */
  openCount(orgId: string, projectId: string) {
    const p = this.project(orgId, projectId)
    const ids = this.listIds(orgId, projectId)
    if (!ids || !p?.statuses) return p?.openCount ?? 0
    const done = new Set(p.statuses.filter((s) => s.category === 'done').map((s) => s.id))
    return ids.filter((id) => {
      const r = this.issue(orgId, id)
      return !!r && !r.failed && !done.has(r.statusId)
    }).length
  }
  /** A partial list's counts refer only to the rows currently loaded. */
  listIncomplete(orgId: string, projectId: string) {
    const list = this.qc.getQueryData<IdList>(issuesKeys.issueList(orgId, projectId))
    return !!list && (list.loaded === false || !!list.nextCursor)
  }
  /** The ids of a project's issue list, newest first. */
  listIds(orgId: string, projectId: string) {
    return this.qc.getQueryData<IdList>(issuesKeys.issueList(orgId, projectId))?.ids
  }
  private setIssue(orgId: string, row: IssueRow) {
    const current = this.issue(orgId, row.id)
    if (current && current.revision > row.revision) return
    this.qc.setQueryData(issuesKeys.issueRow(orgId, row.id), row)
    this.notify()
  }
  private patchIssue(orgId: string, id: string, patch: Partial<IssueRow>) {
    const row = this.issue(orgId, id)
    if (row) this.setIssue(orgId, { ...row, ...patch })
  }
  /** A project's catalog changed (statuses, types, labels): the command's result replaces the cached row. */
  applyProject(orgId: string, row: ProjectRow) {
    this.setProject(orgId, row)
  }
  /** Seed the shared rows from Today, then restore pending local changes. */
  applyToday(orgId: string, items: import('./today').TodayItem[]) {
    for (const { project, statuses, issue } of items) {
      this.setProject(orgId, { ...project, statuses })
      this.setIssue(orgId, issue)
    }
    this.reapplyOrg(orgId)
  }
  private setProject(orgId: string, row: ProjectRow) {
    const cur = this.project(orgId, row.id)
    this.qc.setQueryData<ProjectRow>(issuesKeys.project(orgId, row.id), {
      ...cur,
      ...row,
      statuses: row.statuses ?? cur?.statuses,
      types: row.types ?? cur?.types,
      labels: row.labels ?? cur?.labels,
      members: row.members ?? cur?.members,
      attributes: row.attributes ?? cur?.attributes,
    })
    this.notify()
  }
  private patchList(orgId: string, projectId: string, fn: (ids: string[]) => string[]) {
    const key = issuesKeys.issueList(orgId, projectId)
    const l = this.qc.getQueryData<IdList>(key)
    this.qc.setQueryData<IdList>(key, l ? { ...l, ids: fn(l.ids) } : { ids: fn([]), loaded: false })
    this.notify()
  }
  private reapplyFor(target: string) {
    this.queue.reapply((e) => e.target === target)
  }
  /**
   * After a list or project read, put back what queued commands changed. A
   * description in conflict is left alone: re-running it would rebuild its
   * stale notice and lose a failed or finished "keep as version" (FEN-133).
   */
  private reapplyOrg(orgId: string) {
    this.queue.reapply((e) => e.orgId === orgId && e.name.startsWith('issues.') && e.name !== 'issues.UpdateDescription')
  }

  // ---- queries ----------------------------------------------------------------

  /** projects(workspace): every page of the workspace's projects, as ids. */
  projectsQuery(orgId: string, wsId: string) {
    return queryOptions({
      queryKey: issuesKeys.projects(orgId, wsId),
      queryFn: async ({ signal }): Promise<IdList> => {
        const ids: string[] = []
        let cursor: string | undefined
        do {
          const page = await getProjects(orgId, wsId, cursor, signal)
          for (const p of page.projects) {
            this.setProject(orgId, p)
            ids.push(p.id)
          }
          cursor = page.nextCursor
        } while (cursor)
        return { ids }
      },
      staleTime: 30_000,
    })
  }

  /**
   * The first issue page is available without waiting for the remaining pages.
   * The project's plain list ('all': no filters, newest first) holds every
   * create and drives the counts; another view's list is the server's
   * filtered and sorted pages (FR-47), shown merged with this tab's rows.
   */
  issueListQuery(orgId: string, projectId: string, view: ListView = DEFAULT_VIEW) {
    const k = viewKey(view)
    if (k !== 'all') return this.viewListQuery(orgId, projectId, view, k)
    const params = viewParams(DEFAULT_VIEW, localDate())
    return queryOptions({
      queryKey: issuesKeys.issueList(orgId, projectId),
      queryFn: async ({ signal }): Promise<IdList> => {
        await Promise.race([this.queue.loaded, new Promise((r) => setTimeout(r, 3000))])
        const previous = this.qc.getQueryData<IdList>(issuesKeys.issueList(orgId, projectId))
        const loadingPage = this.pageLoads.get(`${orgId}:${projectId}:all`)
        if (loadingPage) await loadingPage
        const before = this.qc.getQueryData<IdList>(issuesKeys.issueList(orgId, projectId)) ?? previous
        const beforeIds = new Set(before?.ids ?? [])
        const optimistic = new Set((before?.ids ?? []).filter((id) => {
          const row = this.issue(orgId, id)
          return !!row && (!!row.pending || !!row.failed || !!row.commandId)
        }))
        // Newer issues can shift a previously loaded row onto the next page.
        // Keep fetching until those rows are found or the list is exhausted.
        const remaining = new Set([...beforeIds].filter((id) => !optimistic.has(id)))
        const ids: string[] = []
        const refreshed: IssueJSON[] = []
        let project: ProjectRow | undefined
        let nextCursor: string | undefined
        let groups: GroupCountJSON[] | undefined
        let pagesLoaded = 0
        const loadedPages = before?.loaded ? (before.pagesLoaded ?? 1) : 1
        const wasComplete = !!before?.loaded && !before.nextCursor
        do {
          const page = await getIssues(orgId, projectId, nextCursor, signal, params)
          project = { ...page.project, statuses: page.statuses, types: page.types, labels: page.labels, members: page.members, attributes: page.attributes }
          this.noteParents(page.parents)
          for (const i of page.issues) { refreshed.push(i); ids.push(i.id); remaining.delete(i.id) }
          nextCursor = page.nextCursor
          groups = page.groups ?? groups
          pagesLoaded++
        } while (nextCursor && (wasComplete || pagesLoaded < loadedPages || remaining.size > 0))
        if (project) this.setProject(orgId, project)
        for (const i of refreshed) this.setIssue(orgId, { ...i })
        // Preserve creates acknowledged while the request was in flight, but
        // discard server rows no longer present in the refreshed pages.
        const current = this.qc.getQueryData<IdList>(issuesKeys.issueList(orgId, projectId))
        for (const id of current?.ids ?? []) if (!beforeIds.has(id) || optimistic.has(id)) ids.unshift(id)
        this.qc.setQueryData<IdList>(issuesKeys.issueList(orgId, projectId), { ids: [...new Set(ids)], nextCursor, loaded: true, pagesLoaded, groups })
        this.notify()
        this.reapplyOrg(orgId)
        return this.qc.getQueryData<IdList>(issuesKeys.issueList(orgId, projectId)) ?? { ids }
      },
      staleTime: (query) => query.state.data?.loaded === false ? 0 : 30_000,
      retry: (n, err) => !(err instanceof ApiError && err.status > 0 && err.status < 500) && n < 1,
    })
  }

  /** A filtered or sorted view's server list: as many pages as were loaded before, then more on request. */
  private viewListQuery(orgId: string, projectId: string, view: ListView, k: string) {
    const key = issuesKeys.issueList(orgId, projectId, k)
    return queryOptions({
      queryKey: key,
      queryFn: async ({ signal }): Promise<IdList> => {
        await Promise.race([this.queue.loaded, new Promise((r) => setTimeout(r, 3000))])
        const loadingPage = this.pageLoads.get(`${orgId}:${projectId}:${k}`)
        if (loadingPage) await loadingPage
        const before = this.qc.getQueryData<IdList>(key)
        const loadedPages = before?.loaded ? (before.pagesLoaded ?? 1) : 1
        const params = viewParams(view, localDate())
        const ids: string[] = []
        let nextCursor: string | undefined
        let groups: GroupCountJSON[] | undefined
        let pagesLoaded = 0
        do {
          const page = await getIssues(orgId, projectId, nextCursor, signal, params)
          this.setProject(orgId, { ...page.project, statuses: page.statuses, types: page.types, labels: page.labels, members: page.members, attributes: page.attributes })
          this.noteParents(page.parents)
          for (const i of page.issues) { this.setIssue(orgId, { ...i }); ids.push(i.id) }
          nextCursor = page.nextCursor
          groups = page.groups ?? groups
          pagesLoaded++
        } while (nextCursor && pagesLoaded < loadedPages)
        const out: IdList = { ids: [...new Set(ids)], nextCursor, loaded: true, pagesLoaded, groups }
        this.qc.setQueryData<IdList>(key, out)
        this.notify()
        this.reapplyOrg(orgId)
        return out
      },
      staleTime: 30_000,
      retry: (n, err) => !(err instanceof ApiError && err.status > 0 && err.status < 500) && n < 1,
    })
  }

  /** Load the view's next page without discarding rows or optimistic changes on failure. */
  async loadMore(orgId: string, projectId: string, view: ListView = DEFAULT_VIEW) {
    const k = viewKey(view)
    const key = issuesKeys.issueList(orgId, projectId, k)
    const loadKey = `${orgId}:${projectId}:${k}`
    if (this.pageLoads.has(loadKey) || this.qc.isFetching({ queryKey: key, exact: true })) return
    const list = this.qc.getQueryData<IdList>(key)
    if (!list?.nextCursor || list.loadingMore) return
    const cursor = list.nextCursor
    const params = viewParams(view, localDate())
    this.qc.setQueryData<IdList>(key, { ...list, loadingMore: true, loadError: undefined })
    this.notify()
    const run = async () => { try {
      const page = await this.qc.fetchQuery({
        queryKey: ['issues', orgId, 'issuePage', projectId, k, cursor],
        queryFn: ({ signal }) => getIssues(orgId, projectId, cursor, signal, params),
        staleTime: 0,
        retry: false,
      })
      const current = this.qc.getQueryData<IdList>(key)
      if (!current || current.nextCursor !== cursor) return
      this.setProject(orgId, { ...page.project, statuses: page.statuses, types: page.types, labels: page.labels, members: page.members, attributes: page.attributes })
      this.noteParents(page.parents)
      for (const i of page.issues) this.setIssue(orgId, { ...i })
      this.qc.setQueryData<IdList>(key, { ...current, ids: [...new Set([...current.ids, ...page.issues.map((i) => i.id)])], nextCursor: page.nextCursor, pagesLoaded: (current.pagesLoaded ?? 1) + 1, loadingMore: false, groups: page.groups ?? current.groups })
      this.reapplyOrg(orgId)
    } catch {
      const current = this.qc.getQueryData<IdList>(key)
      if (current?.nextCursor === cursor) this.qc.setQueryData<IdList>(key, { ...current, loadingMore: false, loadError: 'More issues could not be loaded.' })
    } finally {
      this.notify()
    } }
    const task = run()
    this.pageLoads.set(loadKey, task)
    try { await task } finally { if (this.pageLoads.get(loadKey) === task) this.pageLoads.delete(loadKey) }
  }

  /** One issue by key, with its description (seeds issueRow, issueDetail and the project). */
  issueByKeyQuery(orgId: string, key: string) {
    return queryOptions({
      queryKey: issuesKeys.issueKey(orgId, key),
      queryFn: async ({ signal }): Promise<IssueRef> => {
        await Promise.race([this.queue.loaded, new Promise((r) => setTimeout(r, 3000))])
        const v = await getIssueByKey(orgId, key, signal)
        const { description, ...row } = v.issue
        if (v.parent) this.noteParents([v.parent])
        const live = this.liveReads.delete(row.id)
        this.setProject(orgId, { ...v.project, statuses: v.statuses, types: v.types, labels: v.labels, members: v.members, attributes: v.attributes })
        this.setIssue(orgId, { ...row })
        this.queue.reapply((e) => e.target === row.id && e.name !== 'issues.UpdateDescription')
        const pending = this.pendingDescription(row.id)
        const detailKey = issuesKeys.issueDetail(orgId, row.id)
        const held = this.qc.getQueryData<IssueDetail>(detailKey)
        const base = this.acked.get(row.id)
        const stale = this.stale.get(row.id)
        if (stale) {
          if (row.contentRevision > stale.latestRevision) {
            this.stale.set(row.id, { ...stale, latest: description as Doc, latestRevision: row.contentRevision })
            this.notify()
          }
          if (!held) this.qc.setQueryData<IssueDetail>(detailKey, { description: stale.local, contentRevision: stale.baseRevision ?? 0 })
        } else if (pending) {
          this.qc.setQueryData<IssueDetail>(detailKey, { description: pending, contentRevision: this.acked.get(row.id) ?? row.contentRevision })
        } else {
          if (held && base !== undefined && row.contentRevision > base && live && this.editorSnapshots.has(row.id)) {
            this.incoming.delete(row.id)
            this.stale.set(row.id, { latest: description as Doc, latestRevision: row.contentRevision, baseRevision: base, local: held.description, clean: true })
            const draft = this.editorSnapshots.get(row.id)?.()
            if (draft) this.updateStaleDescription(orgId, row.id, draft)
            this.notify()
          } else {
            this.readDescription(row.id, detailKey, { description: description as Doc, contentRevision: row.contentRevision })
          }
        }
        return { id: row.id, projectId: row.projectId, parent: v.parent ?? null, subIssues: v.subIssues ?? [] }
      },
      staleTime: 30_000,
      retry: (n, err) => !(err instanceof ApiError && err.status > 0 && err.status < 500) && n < 1,
    })
  }

  /**
   * Stores a description read from the server. `acked` is the revision the held
   * tree (and so any editor) builds on: a newer read does not move it, or the
   * next write from the old tree would replace the newer one unnoticed. It waits
   * in `incoming` until the view takes it.
   */
  private readDescription(issueId: string, detailKey: readonly unknown[], next: IssueDetail) {
    if (this.stale.has(issueId)) {
      this.qc.setQueryData<IssueDetail>(detailKey, next)
      return
    }
    const known = this.acked.get(issueId)
    if (known !== undefined && this.qc.getQueryData(detailKey)) {
      // An older answer than what is held changes nothing.
      if (next.contentRevision < known) return
      if (next.contentRevision > known) {
        this.incoming.set(issueId, next)
        this.notify()
        return
      }
    }
    this.hold(issueId, detailKey, next)
  }

  /** Makes a read description the held one: the tree and the base writes build on move together. */
  private hold(issueId: string, detailKey: readonly unknown[], next: IssueDetail) {
    this.incoming.delete(issueId)
    this.acked.set(issueId, next.contentRevision)
    this.qc.setQueryData<IssueDetail>(detailKey, next)
  }

  /** A newer description than the one held, waiting to be taken. */
  incomingOf(issueId: string) {
    return this.incoming.get(issueId)
  }

  /**
   * Takes the newer description: the caller rebuilds its editor from it. Not
   * while this tab has writes of its own waiting: those meet the stale notice.
   */
  adoptIncoming(orgId: string, issueId: string): boolean {
    const next = this.incoming.get(issueId)
    if (!next || this.stale.has(issueId) || this.pendingDescription(issueId)) return false
    this.hold(issueId, issuesKeys.issueDetail(orgId, issueId), next)
    this.notify()
    return true
  }

  private pendingDescription(issueId: string): Doc | undefined {
    let last: Doc | undefined
    for (const e of this.queue.entries()) if (e.name === 'issues.UpdateDescription' && e.target === issueId) last = (e.payload as DescriptionP).content
    return last
  }

  /** Keep a live read from replacing a tree that is already open. */
  markLiveRead(id: string) {
    if (this.editorSnapshots.has(id)) this.liveReads.add(id)
  }

  registerEditorSnapshot(issueId: string, read: () => Doc | undefined) {
    this.editorSnapshots.set(issueId, read)
    return () => {
      if (this.editorSnapshots.get(issueId) !== read) return
      this.editorSnapshots.delete(issueId)
      this.liveReads.delete(issueId)
    }
  }

  updateStaleDescription(orgId: string, issueId: string, content: Doc) {
    const stale = this.stale.get(issueId)
    if (!stale || !stale.clean && JSON.stringify(stale.local) === JSON.stringify(content)) return
    const payload = { orgId, issueId, content }
    if (!this.queue.updateConflict('issues.UpdateDescription', issueId, payload) &&
      !this.queue.restoreConflict({ orgId, name: 'issues.UpdateDescription', target: issueId, payload, baseHint: stale.baseRevision }, stale.latest, stale.latestRevision)) return
    this.stale.set(issueId, { ...stale, local: content, clean: false, kept: undefined })
    this.notify()
  }

  // ---- description state ------------------------------------------------------

  staleOf(issueId: string) {
    return this.stale.get(issueId)
  }
  keepStale(orgId: string, issueId: string) {
    const stale = this.stale.get(issueId)
    const base = stale?.baseRevision ?? this.queue.find((e) => e.name === 'issues.UpdateDescription' && e.target === issueId && e.state === 'conflict')?.baseHint
    if (!stale || base === undefined || !this.history) return false
    if (this.queue.find((e) => e.target === `keep:${issueId}` && e.state !== 'failed' && JSON.stringify(e.payload.content) === JSON.stringify(stale.local))) return true
    this.stale.set(issueId, { ...stale, keepFailed: false })
    this.history.keepAsVersion(orgId, 'issue', issueId, base, stale.local)
    return true
  }
  get storageFailed() {
    return this.queue.storageFailed
  }
  saveErrorOf(issueId: string) {
    return this.saveErrors.get(issueId)
  }
  savedAtOf(issueId: string) {
    return this.savedAt.get(issueId)
  }
  savingOf(issueId: string) {
    return this.queue.entries().some((e) => e.target === issueId && e.name === 'issues.UpdateDescription' && e.state !== 'failed')
  }
  /** True while any command waits on a network or 5xx retry. */
  get offline() {
    return this.queue.offline
  }
  /** A failed command still waiting on target (Retry or Discard), if any. */
  failedFor(target: string) {
    return this.queue.find((e) => e.target === target && e.state === 'failed')
  }

  /** Today creates remain recoverable even if their project list cannot load. */
  pendingToday(orgId: string) {
    return this.queue.entries().filter((e) => e.orgId === orgId && e.userId === this.userId && e.name === 'issues.CreateIssue' && (e.payload as CreateIssueP).today)
  }

  keptNoticeOf(issueId: string) {
    return this.keptNotice.get(issueId)
  }
  dismissKept(issueId: string) {
    void this.queue.trackConflictWrite(() => this.outbox.deleteConflict(ISSUE_CONFLICT + issueId)).catch(() => undefined)
    if (this.keptNotice.delete(issueId)) this.notify()
  }

  /** KeepAsVersion answered for a stale description; the kept number is stored until dismissed. */
  keptAs(orgId: string, issueId: string, saved: SavedJSON | undefined, keptContent: Doc) {
    const s = this.stale.get(issueId)
    if (s && JSON.stringify(s.local) !== JSON.stringify(keptContent)) {
      this.stale.set(issueId, { ...s, kept: undefined, latestBy: saved?.latestBy })
      this.notify()
      return
    }
    if (saved) {
      const n = saved.version.number
      const userId = this.userId ?? ''
      void this.queue.trackConflictWrite(() => this.outbox.putConflict({ pageId: ISSUE_CONFLICT + issueId, orgId, userId, latest: null, latestRevision: s?.latestRevision ?? 0, local: null, kept: n })).catch(() => undefined)
      if (s) this.stale.set(issueId, { ...s, kept: n, latestBy: saved.latestBy, keepFailed: false })
      else this.keptNotice.set(issueId, n)
    } else if (s) {
      this.stale.set(issueId, { ...s, keepFailed: true })
    }
    this.notify()
  }

  /** Reads the issue again from the server (after a restore): description, counters, title and status. */
  async reloadFromServer(orgId: string, issueId: string) {
    const key = this.issue(orgId, issueId)?.key
    if (!key) {
      // Not in the row cache: every issue read of the org refetches.
      await this.qc.invalidateQueries({ queryKey: issuesKeys.all(orgId) })
      return
    }
    const v = await getIssueByKey(orgId, key)
    const { description, ...row } = v.issue
    this.setIssue(orgId, { ...row })
    this.acked.set(row.id, row.contentRevision)
    this.incoming.delete(row.id)
    this.stale.delete(row.id)
    this.saveErrors.delete(row.id)
    this.qc.setQueryData<IssueDetail>(issuesKeys.issueDetail(orgId, row.id), { description: description as Doc, contentRevision: row.contentRevision })
    this.notify()
  }

  /** Reload after a stale write: the latest tree replaces this tab's, and autosave resumes. */
  reloadStale(orgId: string, issueId: string) {
    const s = this.stale.get(issueId)
    if (!s || s.persisting || this.queue.storageFailed) return
    this.queue.resolveConflict('issues.UpdateDescription', issueId)
    this.stale.delete(issueId)
    if (s.kept) this.keptNotice.set(issueId, s.kept)
    else void this.queue.trackConflictWrite(() => this.outbox.deleteConflict(ISSUE_CONFLICT + issueId)).catch(() => undefined)
    this.saveErrors.delete(issueId)
    this.acked.set(issueId, s.latestRevision)
    this.incoming.delete(issueId)
    this.qc.setQueryData<IssueDetail>(issuesKeys.issueDetail(orgId, issueId), { description: s.latest, contentRevision: s.latestRevision })
    this.notify()
  }

  // ---- actions ----------------------------------------------------------------

  /**
   * issues.CreateProject through the queue. Resolves with the project once
   * the server confirms; a refusal (prefix_taken, invalid input) rejects and
   * leaves nothing behind.
   */
  createProject(orgId: string, workspaceId: string, name: string, keyPrefix: string, projectId: string = newId()): Promise<ProjectRow> {
    return new Promise((resolve, reject) => {
      this.queue.enqueue({
        orgId,
        name: 'issues.CreateProject',
        target: projectId,
        create: true,
        payload: { orgId, projectId, workspaceId, name: name.trim(), keyPrefix } satisfies CreateProjectP,
      })
      this.projectWaiters.set(projectId, { resolve, reject })
    })
  }

  /** Whether the create of projectId is still with the queue, and whether it waits on a network retry. */
  projectCreate(projectId: string): { queued: boolean; offline: boolean } {
    const e = this.queue.find((x) => x.name === 'issues.CreateProject' && x.target === projectId)
    return { queued: !!e, offline: e?.state === 'retrying' }
  }

  /** Sends waiting commands now (Try again while offline). */
  retryNow() {
    this.queue.retryNow()
  }

  /** The dialog that waited for projectId is gone: a late answer no longer reaches it. */
  forgetProjectCreate(projectId: string) {
    this.projectWaiters.delete(projectId)
  }

  /** Quick-add: the issue shows at once with a pending key; returns its id. With parentId, a sub-issue of that issue (BEN-43). */
  createIssue(orgId: string, projectId: string, title: string, parentId?: string, todayDate?: string, todayWorkspaceId?: string) {
    const issueId = newId()
    this.queue.enqueue({
      orgId,
      name: 'issues.CreateIssue',
      target: issueId,
      deps: parentId ? [projectId, parentId] : [projectId],
      // The server numbers issues as they arrive, so they go in the order they were added (FEN-202).
      lane: `create-issue:${projectId}`,
      create: true,
      payload: { orgId, issueId, projectId, title: title.trim(), ...(parentId ? { parent: parentId } : {}), ...(todayDate ? { today: true } : {}) } satisfies CreateIssueP,
      ...(todayDate ? { meta: { todayDate, ...(todayWorkspaceId ? { todayWorkspaceId } : {}) } } : {}),
    })
    return issueId
  }

  /** Makes the issue a sub-issue of parentId ('' makes it top-level again). */
  setParent(orgId: string, issueId: string, parentId: string) {
    this.queue.enqueue({ orgId, name: 'issues.SetParent', target: issueId, payload: { orgId, issueId, parentId } satisfies SetParentP })
  }

  /**
   * history.TrashItem on an issue (AD-28): with sub-issues, `subIssues`
   * says whether they go too or stay without a parent. Not queued: the
   * answer (or refusal) is shown in place. The rows leave the list at once.
   */
  async trashIssue(orgId: string, issueId: string, subIssues?: 'trash' | 'detach'): Promise<ItemTrashed> {
    const projectId = this.issue(orgId, issueId)?.projectId
    const res = await command<ItemTrashed>('history.TrashItem', { orgId, itemKind: 'issue', itemId: issueId, ...(subIssues ? { subIssues } : {}) })
    const gone = new Set(res.result.items.map((i) => i.id))
    for (const d of res.result.detached ?? []) this.patchIssue(orgId, d.id, { parentId: '' })
    if (projectId) this.patchList(orgId, projectId, (ids) => ids.filter((id) => !gone.has(id)))
    for (const id of gone) {
      const key = this.issue(orgId, id)?.key
      if (key) this.qc.removeQueries({ queryKey: issuesKeys.issueKey(orgId, key), exact: true })
    }
    void this.qc.invalidateQueries({ queryKey: ['links', orgId] })
    this.notify()
    return res.result
  }

  setStatus(orgId: string, issueId: string, statusId: string) {
    this.queue.enqueue({ orgId, name: 'issues.SetStatus', target: issueId, payload: { orgId, issueId, statusId } satisfies SetStatusP })
  }

  setType(orgId: string, issueId: string, typeId: string) {
    this.queue.enqueue({ orgId, name: 'issues.SetType', target: issueId, payload: { orgId, issueId, typeId } satisfies SetTypeP })
  }

  setPriority(orgId: string, issueId: string, priority: Priority) {
    this.queue.enqueue({ orgId, name: 'issues.SetPriority', target: issueId, payload: { orgId, issueId, priority } satisfies SetPriorityP })
  }

  /** Assigns the issue to a project member ('' unassigns). */
  setAssignee(orgId: string, issueId: string, assigneeId: string) {
    this.queue.enqueue({ orgId, name: 'issues.SetAssignee', target: issueId, payload: { orgId, issueId, assigneeId } satisfies SetAssigneeP })
  }

  /** Adds and removes labels (by id) in one write. */
  changeLabels(orgId: string, issueId: string, add: string[], remove: string[]) {
    if (!add.length && !remove.length) return
    this.queue.enqueue({ orgId, name: 'issues.ChangeLabels', target: issueId, payload: { orgId, issueId, add, remove } satisfies ChangeLabelsP })
  }

  /** Sets the due date, YYYY-MM-DD ('' clears it). */
  setDueDate(orgId: string, issueId: string, dueDate: string) {
    this.queue.enqueue({ orgId, name: 'issues.SetDueDate', target: issueId, payload: { orgId, issueId, dueDate } satisfies SetDueDateP })
  }

  /**
   * Moves the issue within its project's order by hand (AD-12), next to issues the server knows. The
   * server picks the place from its own order, so a project's moves go one at a time, as they were made.
   * With `afterLast`, a refusal of the issue's last queued change drops this move too.
   */
  reorder(orgId: string, issueId: string, place: Neighbours, afterLast = false) {
    const follows = afterLast ? this.queue.entries().findLast((e) => e.target === issueId)?.commandId : undefined
    this.queue.enqueue({
      orgId,
      name: 'issues.Reorder',
      target: issueId,
      lane: `reorder:${this.issue(orgId, issueId)?.projectId ?? ''}`,
      payload: { orgId, issueId, ...place } satisfies ReorderP,
      ...(follows ? { meta: { follows } } : {}),
    })
  }

  /** Takes back the moves that only made sense with the refused change `e`. */
  private dropFollowing(e: OutboxEntry) {
    for (const move of this.queue.drop((x) => x.name === 'issues.Reorder' && x.meta?.follows === e.commandId)) {
      this.patchIssue(move.orgId, move.target, (move.prev ?? {}) as Partial<IssueRow>)
      for (const x of this.queue.entries()) if (x.name === move.name && x.target === move.target) this.queue.update(x, { prev: move.prev })
      this.staleOrder(move.orgId, move.target)
    }
  }

  /** Has the lists of the issue's project read again. */
  private staleOrder(orgId: string, issueId: string) {
    const projectId = this.issue(orgId, issueId)?.projectId
    if (projectId) void this.qc.invalidateQueries({ queryKey: ['issues', orgId, 'issueList', projectId] })
  }

  /** The first rank among the project's cached issues ('' when there is none). */
  private topRank(orgId: string, projectId: string): string {
    const lists = this.qc.getQueriesData<IdList>({ queryKey: ['issues', orgId, 'issueList', projectId] })
    let top = ''
    for (const id of new Set(lists.flatMap(([, l]) => l?.ids ?? []))) {
      const rank = this.issue(orgId, id)?.rank
      if (rank && (!top || rank < top)) top = rank
    }
    return top
  }

  /** Sets a custom attribute's value (by attribute id); null or '' clears it. */
  setAttribute(orgId: string, issueId: string, attribute: string, value: string | number | null) {
    this.queue.enqueue({ orgId, name: 'issues.SetAttribute', target: issueId, payload: { orgId, issueId, attribute, value } satisfies SetAttributeP })
  }

  /** A comment moved the issue's revision on (it is not a field change: nothing else of the row changed). */
  noteRevision(orgId: string, issueId: string, revision: number) {
    const row = this.issue(orgId, issueId)
    if (row && revision > row.revision) this.patchIssue(orgId, issueId, { revision })
  }

  setTitle(orgId: string, issueId: string, title: string, opts: { keepalive?: boolean } = {}) {
    this.queue.enqueue({ orgId, name: 'issues.SetTitle', target: issueId, payload: { orgId, issueId, title: title.trim() } satisfies SetTitleP, keepalive: opts.keepalive })
  }

  /** Autosave of a description: one write per issue in the queue at a time, merged into the newest tree. */
  updateDescription(orgId: string, issueId: string, content: Doc, opts: { keepalive?: boolean } = {}) {
    if (this.stale.has(issueId)) return
    this.saveErrors.delete(issueId)
    const earlier = [...this.queue.entries()].reverse().find((e) => e.name === 'issues.UpdateDescription' && e.target === issueId)
    this.queue.enqueue({
      orgId,
      name: 'issues.UpdateDescription',
      target: issueId,
      coalesce: `description:${issueId}`,
      baseHint: this.acked.get(issueId) ?? earlier?.baseHint ?? 0,
      payload: { orgId, issueId, content } satisfies DescriptionP,
      keepalive: opts.keepalive,
    })
  }

  retry(commandId: string) {
    this.queue.retry(commandId)
  }

  discard(commandId: string) {
    this.queue.discard(commandId)
  }

  // ---- handlers ---------------------------------------------------------------

  private registerHandlers() {
    const q = this.queue

    q.register('issues.CreateProject', {
      acked: (e, res) => {
        const p = res as ProjectWrittenJSON
        this.setProject(e.orgId, p)
        const key = issuesKeys.projects(e.orgId, p.workspaceId)
        const l = this.qc.getQueryData<IdList>(key)
        if (l && !l.ids.includes(p.id)) this.qc.setQueryData<IdList>(key, { ids: [...l.ids, p.id] })
        this.notify()
        this.projectWaiters.get(e.target)?.resolve(this.project(e.orgId, p.id)!)
        this.projectWaiters.delete(e.target)
      },
      rejected: (e, err) => {
        // Nothing is shown before the server confirms: a refused create leaves nothing behind.
        const w = this.projectWaiters.get(e.target)
        this.projectWaiters.delete(e.target)
        q.discard(e.commandId)
        if (w) w.reject(err)
        else this.emit({ kind: 'rejected', orgId: e.orgId, id: e.target, title: (e.payload as CreateProjectP).name, message: issuesErrorCopy(err), create: true })
      },
    })

    q.register('issues.CreateIssue', {
      apply: (e) => {
        const p = e.payload as CreateIssueP
        const row = this.issue(p.orgId, p.issueId)
        const project = this.project(p.orgId, p.projectId)
        const status = row?.statusId ?? defaultStatus(project?.statuses ?? [])?.id ?? ''
        const type = row?.typeId ?? orderTypes(project?.types ?? [])[0]?.id ?? ''
        const now = new Date().toISOString()
        this.setIssue(p.orgId, {
          ...(row ?? {
            id: p.issueId,
            projectId: p.projectId,
            number: 0,
            key: null,
            title: p.title,
            statusId: status,
            typeId: type,
            priority: 'none',
            // New issues go on top; the server's answer brings the stored rank.
            rank: rankAbove(this.topRank(p.orgId, p.projectId)),
            parentId: p.parent ?? '',
            ...(p.today ? { assigneeId: e.userId, dueDate: e.meta?.todayDate } : {}),
            revision: 0,
            contentRevision: 0,
            updatedAt: now,
            createdAt: now,
          }),
          pending: e.state !== 'failed',
          failed: e.state === 'failed' ? issuesErrorCopy(e.error ?? { code: 'unavailable' }) : undefined,
          commandId: e.commandId,
        })
        const key = issuesKeys.issueDetail(p.orgId, p.issueId)
        if (!this.qc.getQueryData(key)) this.qc.setQueryData<IssueDetail>(key, { description: EMPTY_DOC, contentRevision: 0 })
        this.patchList(p.orgId, p.projectId, (ids) => (ids.includes(p.issueId) ? ids : [p.issueId, ...ids]))
        return undefined
      },
      acked: (e, res) => {
        const i = res as IssueJSON
        const cur = this.issue(e.orgId, i.id)
        this.setIssue(e.orgId, { ...cur, ...i, pending: false, failed: undefined, commandId: undefined })
        this.patchList(e.orgId, i.projectId, (ids) => (ids.includes(i.id) ? ids : [i.id, ...ids]))
        this.contentAcked(i.id, i.contentRevision)
        this.reapplyFor(i.id)
        this.emit({ kind: 'created', orgId: e.orgId, id: i.id, key: i.key, title: i.title })
        if ((e.payload as CreateIssueP).today) void this.qc.invalidateQueries({ queryKey: ['today', e.orgId] })
      },
      rejected: (e, err) => {
        const p = e.payload as CreateIssueP
        this.patchIssue(p.orgId, p.issueId, { pending: false, failed: issuesErrorCopy(err), commandId: e.commandId })
        this.emit({ kind: 'rejected', orgId: p.orgId, id: p.issueId, title: p.title, message: issuesErrorCopy(err), create: true })
      },
      discarded: (e) => {
        const p = e.payload as CreateIssueP
        this.patchList(p.orgId, p.projectId, (ids) => ids.filter((x) => x !== p.issueId))
        this.qc.removeQueries({ queryKey: issuesKeys.issueRow(p.orgId, p.issueId), exact: true })
        this.qc.removeQueries({ queryKey: issuesKeys.issueDetail(p.orgId, p.issueId), exact: true })
        this.notify()
      },
    })

    // Field commands: the row changes at once; a refusal snaps back to what it replaced.
    const field = <P extends { orgId: string; issueId: string }>(name: string, f: IssueField, read: (r: IssueRow) => Partial<IssueRow>, write: (p: P, r: IssueRow) => Partial<IssueRow>) => {
      q.register(name, {
        apply: (e) => {
          const p = e.payload as P
          const row = this.issue(p.orgId, p.issueId)
          if (!row) return undefined
          const prev = read(row)
          this.patchIssue(p.orgId, p.issueId, write(p, row))
          return prev
        },
        acked: (e, res) => {
          const { respread, ...i } = res as IssueReorderedJSON
          const cur = this.issue(e.orgId, i.id)
          // Every rank of the project is new: this one compares with the others once the lists are read again.
          this.setIssue(e.orgId, { ...cur, ...i, ...(respread && cur ? { rank: cur.rank } : {}), pending: false, failed: undefined })
          if (respread) void this.qc.invalidateQueries({ queryKey: ['issues', e.orgId, 'issueList', i.projectId] })
          this.reapplyFor(i.id)
          void this.qc.invalidateQueries({ queryKey: ['today', e.orgId] })
        },
        rejected: (e, err) => {
          const p = e.payload as P
          if (e.prev && typeof e.prev === 'object') {
            this.patchIssue(p.orgId, p.issueId, e.prev as Partial<IssueRow>)
            for (const x of q.entries()) if (x.name === e.name && x.target === e.target) q.update(x, { prev: e.prev })
          }
          this.dropFollowing(e)
          // The rank put back may be older than the lists: someone may have moved issues since.
          if (f === 'rank') this.staleOrder(p.orgId, p.issueId)
          this.reapplyFor(p.issueId)
          const row = this.issue(p.orgId, p.issueId)
          // A custom attribute's refusal names the attribute, so it shows under that field.
          const attribute = (p as { attribute?: unknown }).attribute
          this.emit({
            kind: 'rejected', orgId: p.orgId, id: p.issueId, title: row?.title ?? '', message: issuesErrorCopy(err), create: false, field: f,
            ...(typeof attribute === 'string' ? { attribute } : {}),
          })
        },
        discarded: (e) => {
          const p = e.payload as P
          if (e.prev && typeof e.prev === 'object') this.patchIssue(p.orgId, p.issueId, e.prev as Partial<IssueRow>)
          this.reapplyFor(p.issueId)
        },
      })
    }
    field<SetStatusP>(
      'issues.SetStatus',
      'status',
      (r) => ({ statusId: r.statusId }),
      (p) => ({ statusId: p.statusId }),
    )
    field<SetTypeP>(
      'issues.SetType',
      'type',
      (r) => ({ typeId: r.typeId }),
      (p) => ({ typeId: p.typeId }),
    )
    field<SetPriorityP>(
      'issues.SetPriority',
      'priority',
      (r) => ({ priority: r.priority }),
      (p) => ({ priority: p.priority }),
    )
    field<SetAssigneeP>(
      'issues.SetAssignee',
      'assignee',
      (r) => ({ assigneeId: r.assigneeId ?? '', assigneeName: r.assigneeName }),
      (p) => ({ assigneeId: p.assigneeId, assigneeName: undefined }),
    )
    field<ChangeLabelsP>(
      'issues.ChangeLabels',
      'labels',
      (r) => ({ labelIds: r.labelIds ?? [] }),
      (p, r) => ({ labelIds: [...(r.labelIds ?? []).filter((id) => !p.remove.includes(id)), ...p.add.filter((id) => !(r.labelIds ?? []).includes(id))] }),
    )
    field<SetDueDateP>(
      'issues.SetDueDate',
      'dueDate',
      (r) => ({ dueDate: r.dueDate ?? '' }),
      (p) => ({ dueDate: p.dueDate }),
    )
    field<SetParentP>(
      'issues.SetParent',
      'parent',
      (r) => ({ parentId: r.parentId ?? '' }),
      (p) => ({ parentId: p.parentId }),
    )
    field<SetAttributeP>(
      'issues.SetAttribute',
      'custom',
      (r) => ({ custom: r.custom ?? {} }),
      (p, r) => {
        const name = this.project(p.orgId, r.projectId)?.attributes?.find((a) => a.id === p.attribute)?.name
        if (!name) return {}
        const custom = { ...(r.custom ?? {}) }
        if (p.value === null || p.value === '') delete custom[name]
        else custom[name] = p.value
        return { custom }
      },
    )
    field<ReorderP>(
      'issues.Reorder',
      'rank',
      (r) => ({ rank: r.rank }),
      (p, r) => ({ rank: rankBetween(p.after && this.issue(p.orgId, p.after)?.rank, p.before && this.issue(p.orgId, p.before)?.rank) ?? r.rank }),
    )
    field<SetTitleP>(
      'issues.SetTitle',
      'title',
      (r) => ({ title: r.title }),
      (p) => ({ title: p.title }),
    )

    q.register('issues.UpdateDescription', {
      prepare: (e) => ({ ...e.payload, baseContentRevision: e.baseHint ?? 0 }),
      apply: (e) => {
        const p = e.payload as DescriptionP
        if (e.error?.code === 'stale_revision') {
          const latest = (e.error.details?.content as Doc | undefined) ?? EMPTY_DOC
          const latestRevision = Number(e.error.details?.contentRevision ?? 0)
          this.stale.set(p.issueId, { latest, latestRevision, local: p.content, ...(e.baseHint !== undefined ? { baseRevision: e.baseHint } : {}), ...(e.state !== 'conflict' ? { persisting: true } : {}) })
          this.keptNotice.delete(p.issueId)
        }
        const key = issuesKeys.issueDetail(p.orgId, p.issueId)
        const c = this.qc.getQueryData<IssueDetail>(key)
        this.qc.setQueryData<IssueDetail>(key, { description: p.content, contentRevision: c?.contentRevision ?? e.baseHint ?? 0 })
        return undefined
      },
      acked: (e, res) => {
        const i = res as IssueJSON
        this.contentAcked(i.id, i.contentRevision)
        const key = issuesKeys.issueDetail(e.orgId, i.id)
        const c = this.qc.getQueryData<IssueDetail>(key)
        if (c) this.qc.setQueryData<IssueDetail>(key, { ...c, contentRevision: i.contentRevision })
        const cur = this.issue(e.orgId, i.id)
        this.setIssue(e.orgId, { ...cur, ...i, pending: false, failed: undefined })
        this.reapplyFor(i.id)
        this.savedAt.set(i.id, Date.now())
        this.notify()
      },
      rejected: async (e, err, isCurrent) => {
        const p = e.payload as DescriptionP
        const sent = (e.sent ?? e.payload) as DescriptionP
        if (err.code === 'stale_revision') {
          const latest = (err.details?.content as Doc | undefined) ?? EMPTY_DOC
          const latestRevision = Number(err.details?.contentRevision ?? 0)
          const base = e.baseHint ?? this.acked.get(p.issueId)
          let local = this.editorSnapshots.get(p.issueId)?.() ?? (e.error?.code === 'stale_revision' ? p.content : this.pendingDescription(p.issueId)) ?? sent.content
          q.retainConflict(e, err, { ...p, content: local })
          this.stale.set(p.issueId, { latest, latestRevision, local, persisting: true })
          this.notify()
          while (true) {
            await q.trackConflictWrite(() => this.outbox.putConflict({ pageId: ISSUE_CONFLICT + p.issueId, orgId: p.orgId, userId: e.userId, latest, latestRevision, local, baseRevision: base }))
            if (!isCurrent()) return
            const newest = this.editorSnapshots.get(p.issueId)?.() ?? (e.payload as DescriptionP).content
            if (JSON.stringify(newest) === JSON.stringify(local)) break
            local = newest
            q.updateConflict('issues.UpdateDescription', p.issueId, { ...p, content: local })
            this.stale.set(p.issueId, { latest, latestRevision, local, persisting: true })
          }
          this.stale.set(p.issueId, { latest, latestRevision, local, ...(base !== undefined ? { baseRevision: base } : {}) })
          q.drop((x) => x.name === 'issues.UpdateDescription' && x.target === p.issueId)
          if (base === undefined || !this.history) this.stale.set(p.issueId, { latest, latestRevision, local, keepFailed: true })
          else this.history.keepAsVersion(p.orgId, 'issue', p.issueId, base, local)
          this.notify()
          return
        }
        this.saveErrors.set(p.issueId, issuesErrorCopy(err))
        this.notify()
      },
    })
  }

  /** A description write (or create) was acknowledged at rev: later queued writes build on it. */
  private contentAcked(issueId: string, rev: number) {
    this.acked.set(issueId, rev)
    const waiting = this.incoming.get(issueId)
    if (waiting && waiting.contentRevision <= rev) this.incoming.delete(issueId)
    for (const x of this.queue.entries()) {
      if (x.name === 'issues.UpdateDescription' && x.target === issueId && !x.sent) this.queue.update(x, { baseHint: rev })
    }
  }
}
