// Projects and issues in the AD-16 data layer: rows cached once each
// (`project`, `issueRow`, `issueDetail`), lists as ids only
// (`projects(workspace)`, `issueList(project, view)`), and every write
// through the one command queue: optimistic quick-add with a pending key,
// failed-create rows, field changes that snap back when refused, and
// base-checked description writes coalesced like page content.

import { queryOptions, type QueryClient } from '@tanstack/react-query'
import type { Doc } from '../editor/schema/model'
import {
  ApiError,
  getIssueByKey,
  getIssues,
  getProjects,
  newId,
  type IssueJSON,
  type SavedJSON,
  type IssueTypeJSON,
  type ProjectJSON,
  type StatusCategory,
  type StatusJSON,
} from './client'
import type { HistoryData } from './history'
import { LIMIT_COPY, MAX_NAME_LENGTH, nameLength, trimName } from './names'
import type { Outbox } from './outbox'
import type { CommandQueue } from './queue'

// ---- rows and keys ----------------------------------------------------------

type RowState = { pending?: boolean; failed?: string; commandId?: string }

/** An issue row. A create the server has not confirmed has no key yet (number 0). */
export type IssueRow = Omit<IssueJSON, 'key' | 'createdBy' | 'createdAt' | 'statusChangedAt' | 'doneAt'> &
  Partial<Pick<IssueJSON, 'createdBy' | 'createdAt' | 'statusChangedAt' | 'doneAt'>> & { key: string | null } & RowState

/** A project row; statuses and types arrive with the project's issue list. */
export type ProjectRow = ProjectJSON & { statuses?: StatusJSON[]; types?: IssueTypeJSON[] }

/** An issue's description as this tab has it, and the last content_revision acknowledged for it. */
export type IssueDetail = { description: Doc; contentRevision: number }

/** A list holds ordered ids only (AD-16). */
export type IdList = { ids: string[] }

export type IssueRef = { id: string; projectId: string }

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

/** The status categories in display order. */
export const CATEGORY_ORDER: StatusCategory[] = ['backlog', 'unstarted', 'started', 'done']

/** Statuses in list order: category order, then rank. */
export function orderStatuses(statuses: StatusJSON[]): StatusJSON[] {
  return [...statuses].sort(
    (a, b) => CATEGORY_ORDER.indexOf(a.category) - CATEGORY_ORDER.indexOf(b.category) || a.rank.localeCompare(b.rank) || a.id.localeCompare(b.id),
  )
}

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

/** UI copy for a refused issues command, keyed by code and reason (Conventions: Copy). */
export function issuesErrorCopy(err: { code: string; details?: Record<string, unknown> }): string {
  const reason = err.details?.reason
  switch (err.code) {
    case 'conflict':
      if (reason === 'prefix_taken') return 'That key prefix is already used in this organization.'
      return 'That change conflicts with the project.'
    case 'validation':
      if (reason === 'status') return 'That status isn’t one of this project’s.'
      if (reason === 'prefix_invalid') return 'Use 2–10 letters A–Z and digits, starting with a letter.'
      if (typeof reason === 'string' && reason.startsWith('title_')) return 'Titles need 1–50 characters.'
      if (typeof reason === 'string' && reason.startsWith('name_')) return 'Names need 1–200 characters.'
      if (reason === 'content') return 'This description has content that can’t be saved.'
      return 'That change isn’t valid.'
    case 'not_found':
      return 'Not found or no access.'
    case 'forbidden':
      return 'You don’t have access to change this.'
    case 'too_large':
      return 'This description is too large to save.'
    default:
      return 'Couldn’t save. Try again.'
  }
}

// ---- events and local state -------------------------------------------------

export type IssuesEvent =
  | { kind: 'created'; orgId: string; id: string; key: string; title: string }
  | { kind: 'rejected'; orgId: string; id: string; title: string; message: string; create: boolean; field?: 'status' | 'title' }

/** A description write refused as stale: autosave is paused until Reload; the local tree is kept as a version (see kb Stale). */
export type StaleDescription = { latest: Doc; latestRevision: number; local: Doc; kept?: number; latestBy?: string; keepFailed?: boolean }

/** Conflicts of issue descriptions share the outbox's conflict store under this prefix. */
export const ISSUE_CONFLICT = 'issue:'

type CreateProjectP = { orgId: string; projectId: string; workspaceId: string; name: string; keyPrefix: string }
type CreateIssueP = { orgId: string; issueId: string; projectId: string; title: string }
type SetStatusP = { orgId: string; issueId: string; statusId: string }
type SetTitleP = { orgId: string; issueId: string; title: string }
type DescriptionP = { orgId: string; issueId: string; content: Doc }
type ProjectResult = ProjectJSON & { statuses: StatusJSON[]; types: IssueTypeJSON[] }

// ---- the data layer ---------------------------------------------------------

export class IssuesData {
  private readonly qc: QueryClient
  private readonly queue: CommandQueue
  private readonly outbox: Outbox
  private acked = new Map<string, number>()
  private stale = new Map<string, StaleDescription>()
  private saveErrors = new Map<string, string>()
  private savedAt = new Map<string, number>()
  private keptNotice = new Map<string, number>()
  // A newer description a read brought while this tab already held one: offered, never slipped under an editor.
  private incoming = new Map<string, IssueDetail>()
  private projectWaiters = new Map<string, { resolve: (p: ProjectRow) => void; reject: (e: ApiError) => void }>()
  private listeners = new Set<() => void>()
  private eventListeners = new Set<(e: IssuesEvent) => void>()
  private version = 0

  private readonly history: HistoryData | undefined
  private userId: string | undefined

  constructor(qc: QueryClient, queue: CommandQueue, outbox: Outbox, history?: HistoryData) {
    this.qc = qc
    this.queue = queue
    this.outbox = outbox
    this.history = history
    this.registerHandlers()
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
    this.userId = userId
    try {
      for (const c of await this.outbox.conflicts()) {
        if (c.userId !== userId || !c.pageId.startsWith(ISSUE_CONFLICT)) continue
        const id = c.pageId.slice(ISSUE_CONFLICT.length)
        if (c.kept) this.keptNotice.set(id, c.kept)
        else this.stale.set(id, { latest: c.latest as Doc, latestRevision: c.latestRevision, local: c.local as Doc })
      }
    } catch {
      // No stored conflicts to show.
    }
    this.notify()
  }

  /** Sign-out: every local issues state goes (the queue and outbox are cleared by the caller). */
  clear() {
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
  /** The ids of a project's issue list, newest first. */
  listIds(orgId: string, projectId: string) {
    return this.qc.getQueryData<IdList>(issuesKeys.issueList(orgId, projectId))?.ids
  }
  private setIssue(orgId: string, row: IssueRow) {
    this.qc.setQueryData(issuesKeys.issueRow(orgId, row.id), row)
    this.notify()
  }
  private patchIssue(orgId: string, id: string, patch: Partial<IssueRow>) {
    const row = this.issue(orgId, id)
    if (row) this.setIssue(orgId, { ...row, ...patch })
  }
  private setProject(orgId: string, row: ProjectRow) {
    const cur = this.project(orgId, row.id)
    this.qc.setQueryData<ProjectRow>(issuesKeys.project(orgId, row.id), {
      ...cur,
      ...row,
      statuses: row.statuses ?? cur?.statuses,
      types: row.types ?? cur?.types,
    })
    this.notify()
  }
  private patchList(orgId: string, projectId: string, fn: (ids: string[]) => string[]) {
    const key = issuesKeys.issueList(orgId, projectId)
    const l = this.qc.getQueryData<IdList>(key)
    if (l) this.qc.setQueryData<IdList>(key, { ids: fn(l.ids) })
    this.notify()
  }
  private reapplyFor(target: string) {
    this.queue.reapply((e) => e.target === target)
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

  /** issueList(project, 'all'): every page of the project's issues, newest first, plus statuses and types. */
  issueListQuery(orgId: string, projectId: string) {
    return queryOptions({
      queryKey: issuesKeys.issueList(orgId, projectId),
      queryFn: async ({ signal }): Promise<IdList> => {
        await Promise.race([this.queue.loaded, new Promise((r) => setTimeout(r, 3000))])
        const ids: string[] = []
        let cursor: string | undefined
        do {
          const page = await getIssues(orgId, projectId, cursor, signal)
          this.setProject(orgId, { ...page.project, statuses: page.statuses, types: page.types })
          for (const i of page.issues) {
            this.setIssue(orgId, { ...i })
            ids.push(i.id)
          }
          cursor = page.nextCursor
        } while (cursor)
        // The server's ids plus what queued commands add (creates not yet confirmed).
        this.qc.setQueryData<IdList>(issuesKeys.issueList(orgId, projectId), { ids })
        this.notify()
        this.queue.reapply((e) => e.orgId === orgId && e.name.startsWith('issues.'))
        return this.qc.getQueryData<IdList>(issuesKeys.issueList(orgId, projectId)) ?? { ids }
      },
      staleTime: 30_000,
      retry: (n, err) => !(err instanceof ApiError && err.status > 0 && err.status < 500) && n < 1,
    })
  }

  /** One issue by key, with its description (seeds issueRow, issueDetail and the project). */
  issueByKeyQuery(orgId: string, key: string) {
    return queryOptions({
      queryKey: issuesKeys.issueKey(orgId, key),
      queryFn: async ({ signal }): Promise<IssueRef> => {
        await Promise.race([this.queue.loaded, new Promise((r) => setTimeout(r, 3000))])
        const v = await getIssueByKey(orgId, key, signal)
        const { description, ...row } = v.issue
        this.setProject(orgId, { ...v.project, statuses: v.statuses, types: v.types })
        this.setIssue(orgId, { ...row })
        this.queue.reapply((e) => e.target === row.id && e.name !== 'issues.UpdateDescription')
        const pending = this.pendingDescription(row.id)
        const detailKey = issuesKeys.issueDetail(orgId, row.id)
        if (pending) {
          this.qc.setQueryData<IssueDetail>(detailKey, { description: pending, contentRevision: this.acked.get(row.id) ?? row.contentRevision })
        } else {
          this.readDescription(row.id, detailKey, { description: description as Doc, contentRevision: row.contentRevision })
        }
        return { id: row.id, projectId: row.projectId }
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

  // ---- description state ------------------------------------------------------

  staleOf(issueId: string) {
    return this.stale.get(issueId)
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

  keptNoticeOf(issueId: string) {
    return this.keptNotice.get(issueId)
  }
  dismissKept(issueId: string) {
    void this.outbox.deleteConflict(ISSUE_CONFLICT + issueId).catch(() => undefined)
    if (this.keptNotice.delete(issueId)) this.notify()
  }

  /** KeepAsVersion answered for a stale description; the kept number is stored until dismissed. */
  keptAs(orgId: string, issueId: string, saved: SavedJSON | undefined) {
    const s = this.stale.get(issueId)
    if (saved) {
      const n = saved.version.number
      void this.outbox
        .putConflict({ pageId: ISSUE_CONFLICT + issueId, orgId, userId: this.userId ?? '', latest: null, latestRevision: s?.latestRevision ?? 0, local: null, kept: n })
        .catch(() => undefined)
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
    if (!s) return
    this.stale.delete(issueId)
    if (s.kept) this.keptNotice.set(issueId, s.kept)
    else void this.outbox.deleteConflict(ISSUE_CONFLICT + issueId).catch(() => undefined)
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

  /** Quick-add: the issue shows at once with a pending key; returns its id. */
  createIssue(orgId: string, projectId: string, title: string) {
    const issueId = newId()
    this.queue.enqueue({
      orgId,
      name: 'issues.CreateIssue',
      target: issueId,
      deps: [projectId],
      create: true,
      payload: { orgId, issueId, projectId, title: title.trim() } satisfies CreateIssueP,
    })
    return issueId
  }

  setStatus(orgId: string, issueId: string, statusId: string) {
    this.queue.enqueue({ orgId, name: 'issues.SetStatus', target: issueId, payload: { orgId, issueId, statusId } satisfies SetStatusP })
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
        const p = res as ProjectResult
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
        const type = row?.typeId ?? [...(project?.types ?? [])].sort((a, b) => a.rank.localeCompare(b.rank))[0]?.id ?? ''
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
    const field = <P extends { orgId: string; issueId: string }>(name: string, f: 'status' | 'title', read: (r: IssueRow) => Partial<IssueRow>, write: (p: P) => Partial<IssueRow>) => {
      q.register(name, {
        apply: (e) => {
          const p = e.payload as P
          const row = this.issue(p.orgId, p.issueId)
          if (!row) return undefined
          const prev = read(row)
          this.patchIssue(p.orgId, p.issueId, write(p))
          return prev
        },
        acked: (e, res) => {
          const i = res as IssueJSON
          const cur = this.issue(e.orgId, i.id)
          this.setIssue(e.orgId, { ...cur, ...i, pending: false, failed: undefined })
          this.reapplyFor(i.id)
        },
        rejected: (e, err) => {
          const p = e.payload as P
          if (e.prev && typeof e.prev === 'object') {
            this.patchIssue(p.orgId, p.issueId, e.prev as Partial<IssueRow>)
            for (const x of q.entries()) if (x.name === e.name && x.target === e.target) q.update(x, { prev: e.prev })
          }
          this.reapplyFor(p.issueId)
          const row = this.issue(p.orgId, p.issueId)
          this.emit({ kind: 'rejected', orgId: p.orgId, id: p.issueId, title: row?.title ?? '', message: issuesErrorCopy(err), create: false, field: f })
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
      rejected: (e, err) => {
        const p = e.payload as DescriptionP
        const sent = (e.sent ?? e.payload) as DescriptionP
        if (err.code === 'stale_revision') {
          const latest = (err.details?.content as Doc | undefined) ?? EMPTY_DOC
          const latestRevision = Number(err.details?.contentRevision ?? 0)
          const local = this.pendingDescription(p.issueId) ?? sent.content
          q.drop((x) => x.name === 'issues.UpdateDescription' && x.target === p.issueId)
          this.stale.set(p.issueId, { latest, latestRevision, local })
          const base = e.baseHint ?? this.acked.get(p.issueId)
          if (base === undefined || !this.history) this.stale.set(p.issueId, { latest, latestRevision, local, keepFailed: true })
          else this.history.keepAsVersion(p.orgId, 'issue', p.issueId, base, local)
          void this.outbox
            .putConflict({ pageId: ISSUE_CONFLICT + p.issueId, orgId: p.orgId, userId: e.userId, latest, latestRevision, local })
            .catch(() => undefined)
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

/** The issues of a list in display order: grouped by status (category order, then rank), newest first within a group. */
export function groupIssues(statuses: StatusJSON[], rows: IssueRow[]): { status: StatusJSON; issues: IssueRow[] }[] {
  const groups = orderStatuses(statuses).map((status) => ({ status, issues: [] as IssueRow[] }))
  const byId = new Map(groups.map((g) => [g.status.id, g]))
  for (const r of rows) (byId.get(r.statusId) ?? groups[0])?.issues.push(r)
  // Unconfirmed creates (number 0) are the newest.
  const order = (r: IssueRow) => (r.number === 0 ? Number.MAX_SAFE_INTEGER : r.number)
  for (const g of groups) g.issues.sort((a, b) => order(b) - order(a))
  return groups
}
