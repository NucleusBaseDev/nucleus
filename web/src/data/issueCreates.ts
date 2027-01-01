// Creating projects and issues. A project shows once the server confirms it;
// an issue shows at once with a pending key, and a refused one stays as a
// failed row that offers Retry or Discard.

import type { QueryClient } from '@tanstack/react-query'
import type { ProjectWrittenJSON } from './api.gen'
import { ApiError, newId, type IssueJSON, type Priority, type StatusJSON } from './client'
import type { IssueCache } from './issueCache'
import type { IssueDrafts } from './issueDrafts'
import { issuesErrorCopy } from './issueErrors'
import { EMPTY_DOC, issuesKeys, type IdList, type IssueDetail, type IssuesEvent, type ProjectRow } from './issueRows'
import { orderStatuses, orderTypes } from './issueView'
import type { OutboxEntry } from './outbox'
import type { CommandHandler, CommandQueue } from './queue'
import { rankAbove } from './rank'
import type { Signals } from './signals'

type CreateProjectP = { orgId: string; projectId: string; workspaceId: string; name: string; keyPrefix: string }
/** What a new issue starts with, other than the project's defaults. */
export type NewIssueFields = { statusId?: string; typeId?: string; priority?: Priority }
type CreateIssueP = { orgId: string; issueId: string; projectId: string; title: string; parent?: string; today?: boolean } & NewIssueFields

/** The status a new issue gets: the first unstarted one. */
function defaultStatus(statuses: StatusJSON[]): StatusJSON | undefined {
  return orderStatuses(statuses).find((s) => s.category === 'unstarted') ?? orderStatuses(statuses)[0]
}

type Deps = { qc: QueryClient; queue: CommandQueue; cache: IssueCache; drafts: IssueDrafts; signals: Signals<IssuesEvent> }

export class IssueCreates {
  private readonly deps: Deps
  /** The dialogs waiting for a project, by its id. */
  private readonly projectWaiters = new Map<string, { resolve: (p: ProjectRow) => void; reject: (e: ApiError) => void }>()

  constructor(deps: Deps) {
    this.deps = deps
  }

  /** Sign-out: nobody waits any more. */
  clear() {
    for (const w of this.projectWaiters.values()) w.reject(new ApiError(0, 'unavailable', 'signed out'))
    this.projectWaiters.clear()
  }

  createProject(orgId: string, workspaceId: string, name: string, keyPrefix: string, projectId: string): Promise<ProjectRow> {
    return new Promise((resolve, reject) => {
      this.deps.queue.enqueue({
        orgId,
        name: 'issues.CreateProject',
        target: projectId,
        create: true,
        payload: { orgId, projectId, workspaceId, name: name.trim(), keyPrefix } satisfies CreateProjectP,
      })
      this.projectWaiters.set(projectId, { resolve, reject })
    })
  }

  projectCreate(projectId: string): { queued: boolean; offline: boolean } {
    const e = this.deps.queue.find((x) => x.name === 'issues.CreateProject' && x.target === projectId)
    return { queued: !!e, offline: e?.state === 'retrying' }
  }

  forgetProjectCreate(projectId: string) {
    this.projectWaiters.delete(projectId)
  }

  createIssue(orgId: string, projectId: string, title: string, parentId?: string, todayDate?: string, todayWorkspaceId?: string, fields: NewIssueFields = {}) {
    const issueId = newId()
    this.deps.queue.enqueue({
      orgId,
      name: 'issues.CreateIssue',
      target: issueId,
      deps: parentId ? [projectId, parentId] : [projectId],
      // The server numbers issues as they arrive, so they go in the order they were added.
      lane: `create-issue:${projectId}`,
      create: true,
      payload: { orgId, issueId, projectId, title: title.trim(), ...(parentId ? { parent: parentId } : {}), ...(todayDate ? { today: true } : {}), ...fields } satisfies CreateIssueP,
      ...(todayDate ? { meta: { todayDate, ...(todayWorkspaceId ? { todayWorkspaceId } : {}) } } : {}),
    })
    return issueId
  }

  /** The issues that userId added on Today and the server has not confirmed. */
  pendingToday(orgId: string, userId: string | undefined): OutboxEntry[] {
    return this.deps.queue.entries().filter((e) => e.orgId === orgId && e.userId === userId && e.name === 'issues.CreateIssue' && (e.payload as CreateIssueP).today)
  }

  register() {
    this.deps.queue.register('issues.CreateProject', this.projectHandler())
    this.deps.queue.register('issues.CreateIssue', this.issueHandler())
  }

  private projectHandler(): CommandHandler {
    const { qc, queue, cache, signals } = this.deps
    return {
      acked: (e, res) => {
        const p = res as ProjectWrittenJSON
        cache.setProject(e.orgId, p)
        const key = issuesKeys.projects(e.orgId, p.workspaceId)
        const l = qc.getQueryData<IdList>(key)
        if (l && !l.ids.includes(p.id)) qc.setQueryData<IdList>(key, { ids: [...l.ids, p.id] })
        signals.notify()
        this.projectWaiters.get(e.target)?.resolve(cache.project(e.orgId, p.id)!)
        this.projectWaiters.delete(e.target)
      },
      rejected: (e, err) => {
        // Nothing is shown before the server confirms: a refused create leaves nothing behind.
        const w = this.projectWaiters.get(e.target)
        this.projectWaiters.delete(e.target)
        queue.discard(e.commandId)
        if (w) w.reject(err)
        else signals.emit({ kind: 'rejected', orgId: e.orgId, id: e.target, title: (e.payload as CreateProjectP).name, message: issuesErrorCopy(err), create: true })
      },
    }
  }

  private issueHandler(): CommandHandler {
    const { qc, cache, drafts, signals } = this.deps
    return {
      apply: (e) => {
        this.showIssue(e)
        return undefined
      },
      acked: (e, res) => {
        const i = res as IssueJSON
        const cur = cache.issue(e.orgId, i.id)
        cache.setIssue(e.orgId, { ...cur, ...i, pending: false, failed: undefined, commandId: undefined })
        cache.patchList(e.orgId, i.projectId, (ids) => (ids.includes(i.id) ? ids : [i.id, ...ids]))
        cache.settled(e.orgId, i.projectId, i.id)
        drafts.contentAcked(i.id, i.contentRevision)
        cache.reapplyFor(i.id)
        signals.emit({ kind: 'created', orgId: e.orgId, id: i.id, key: i.key, title: i.title })
        if ((e.payload as CreateIssueP).today) void qc.invalidateQueries({ queryKey: ['today', e.orgId] })
      },
      rejected: (e, err) => {
        const p = e.payload as CreateIssueP
        cache.patchIssue(p.orgId, p.issueId, { pending: false, failed: issuesErrorCopy(err), commandId: e.commandId })
        signals.emit({ kind: 'rejected', orgId: p.orgId, id: p.issueId, title: p.title, message: issuesErrorCopy(err), create: true })
      },
      discarded: (e) => {
        const p = e.payload as CreateIssueP
        cache.patchList(p.orgId, p.projectId, (ids) => ids.filter((x) => x !== p.issueId))
        qc.removeQueries({ queryKey: issuesKeys.issueRow(p.orgId, p.issueId), exact: true })
        qc.removeQueries({ queryKey: issuesKeys.issueDetail(p.orgId, p.issueId), exact: true })
        cache.settled(p.orgId, p.projectId, p.issueId, true)
        signals.notify()
      },
    }
  }

  /** The row, empty description and list place of an issue the server has not confirmed. */
  private showIssue(e: OutboxEntry) {
    const { qc, cache } = this.deps
    const p = e.payload as CreateIssueP
    const row = cache.issue(p.orgId, p.issueId)
    const project = cache.project(p.orgId, p.projectId)
    const now = new Date().toISOString()
    // A list may already have it from the server, which made it although its answer got lost.
    cache.changes.open(p.issueId, p.projectId, row?.key ? row : undefined)
    cache.setIssue(p.orgId, {
      ...(row ?? {
        id: p.issueId,
        projectId: p.projectId,
        number: 0,
        key: null,
        title: p.title,
        statusId: p.statusId ?? defaultStatus(project?.statuses ?? [])?.id ?? '',
        typeId: p.typeId ?? orderTypes(project?.types ?? [])[0]?.id ?? '',
        priority: p.priority ?? 'none',
        // New issues go on top; the server's answer brings the stored rank.
        rank: rankAbove(cache.topRank(p.orgId, p.projectId)),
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
    if (!qc.getQueryData(key)) qc.setQueryData<IssueDetail>(key, { description: EMPTY_DOC, contentRevision: 0 })
    cache.patchList(p.orgId, p.projectId, (ids) => (ids.includes(p.issueId) ? ids : [p.issueId, ...ids]))
  }
}
