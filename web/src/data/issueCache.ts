// The project and issue rows of this tab, and the ids in their lists, as the
// query cache holds them (AD-16). Every change to them goes through here, so
// an older answer never replaces a newer row.

import type { QueryClient } from '@tanstack/react-query'
import type { IssueBriefJSON, ProjectJSON } from './client'
import { IssueChanges, type Uncounted } from './issueChanges'
import { issuesKeys, type IdList, type IssueRow, type IssuesEvent, type ProjectRow } from './issueRows'
import type { CommandQueue } from './queue'
import type { Signals } from './signals'

/** What a list page or the issue view says about its project. */
type ProjectPart = { project: ProjectJSON } & Pick<ProjectRow, 'statuses' | 'types' | 'labels' | 'members' | 'deactivatedMembers' | 'attributes'>

export class IssueCache {
  private readonly qc: QueryClient
  private readonly queue: CommandQueue
  private readonly signals: Signals<IssuesEvent>
  /** Keys of parents the server named, by issue id; a key never changes. */
  private readonly parentKeys = new Map<string, string>()
  /** What this tab changed, for the counts the server made before. */
  readonly changes = new IssueChanges()
  /** When the open count of each project's row was read (IssueChanges.mark). */
  private readonly openCountedAt = new Map<string, number>()

  constructor(qc: QueryClient, queue: CommandQueue, signals: Signals<IssuesEvent>) {
    this.qc = qc
    this.queue = queue
    this.signals = signals
  }

  /** Sign-out: the rows go with the query cache, the rest here. */
  clear() {
    this.parentKeys.clear()
    this.changes.clear()
    this.openCountedAt.clear()
  }

  // ---- issues -----------------------------------------------------------------

  issue(orgId: string, id: string) {
    return this.qc.getQueryData<IssueRow>(issuesKeys.issueRow(orgId, id))
  }
  setIssue(orgId: string, row: IssueRow) {
    const current = this.issue(orgId, row.id)
    if (current && current.revision > row.revision) return
    this.qc.setQueryData(issuesKeys.issueRow(orgId, row.id), row)
    this.changes.saw(row)
    this.signals.notify()
  }
  patchIssue(orgId: string, id: string, patch: Partial<IssueRow>) {
    const row = this.issue(orgId, id)
    if (row) this.setIssue(orgId, { ...row, ...patch })
  }
  parentKey(orgId: string, issue: IssueRow): string | undefined {
    if (!issue.parentId) return undefined
    return this.issue(orgId, issue.parentId)?.key ?? this.parentKeys.get(issue.parentId)
  }
  /** Parents the server names beside its rows, which may not be cached themselves. */
  noteParents(parents: IssueBriefJSON[] | undefined) {
    for (const p of parents ?? []) this.parentKeys.set(p.id, p.key)
  }

  // ---- projects ---------------------------------------------------------------

  project(orgId: string, id: string) {
    return this.qc.getQueryData<ProjectRow>(issuesKeys.project(orgId, id))
  }
  /**
   * Stores a project's row; what this answer doesn't carry (statuses, types …) stays as it was. So does
   * the open count, unless this one was read later: `countedAt` is the mark from before the read.
   */
  setProject(orgId: string, row: ProjectRow, countedAt?: number) {
    const cur = this.project(orgId, row.id)
    const recount = !cur || (countedAt !== undefined && countedAt >= (this.openCountedAt.get(row.id) ?? 0))
    if (recount && countedAt !== undefined) this.openCountedAt.set(row.id, countedAt)
    this.qc.setQueryData<ProjectRow>(issuesKeys.project(orgId, row.id), {
      ...cur,
      ...row,
      openCount: recount ? row.openCount : cur.openCount,
      statuses: row.statuses ?? cur?.statuses,
      types: row.types ?? cur?.types,
      labels: row.labels ?? cur?.labels,
      members: row.members ?? cur?.members,
      // Left out when there are none, so it belongs to the members it came with.
      deactivatedMembers: row.members ? row.deactivatedMembers : cur?.deactivatedMembers,
      attributes: row.attributes ?? cur?.attributes,
    })
    this.signals.notify()
  }
  /** Stores the project that came with a list page or an issue. */
  setProjectOf(orgId: string, v: ProjectPart, countedAt: number) {
    this.setProject(orgId, { ...v.project, statuses: v.statuses, types: v.types, labels: v.labels, members: v.members, deactivatedMembers: v.deactivatedMembers, attributes: v.attributes }, countedAt)
  }
  /** Stores a count of the project's open issues. */
  setOpenCount(orgId: string, projectId: string, openCount: number, countedAt: number) {
    const cur = this.project(orgId, projectId)
    if (cur) this.setProject(orgId, { ...cur, openCount }, countedAt)
  }

  // ---- lists ------------------------------------------------------------------

  listIds(orgId: string, projectId: string) {
    return this.qc.getQueryData<IdList>(issuesKeys.issueList(orgId, projectId))?.ids
  }
  patchList(orgId: string, projectId: string, fn: (ids: string[]) => string[]) {
    const key = issuesKeys.issueList(orgId, projectId)
    const l = this.qc.getQueryData<IdList>(key)
    this.qc.setQueryData<IdList>(key, l ? { ...l, ids: fn(l.ids) } : { ids: fn([]), loaded: false })
    this.signals.notify()
  }
  /** The server's count of open issues, with this tab's changes since on top. */
  openCount(orgId: string, projectId: string) {
    const p = this.project(orgId, projectId)
    if (!p) return 0
    const changes = this.changes.since(projectId, this.openCountedAt.get(projectId) ?? 0)
    return Math.max(0, changes.reduce((open, c) => open + openedBy(p, c), p.openCount))
  }
  /** The first rank among the project's cached issues ('' when there is none). */
  topRank(orgId: string, projectId: string): string {
    const lists = this.qc.getQueriesData<IdList>({ queryKey: ['issues', orgId, 'issueList', projectId] })
    let top = ''
    for (const id of new Set(lists.flatMap(([, l]) => l?.ids ?? []))) {
      const rank = this.issue(orgId, id)?.rank
      if (rank && (!top || rank < top)) top = rank
    }
    return top
  }

  // ---- queued changes -----------------------------------------------------------

  /**
   * The server answered the issue's change (`gone`: it is in the trash, or was never made). The counts and
   * places read before are read again: one read meanwhile may or may not have the change in it, and of an
   * issue whose row wasn't here nothing is known.
   */
  settled(orgId: string, projectId: string, id: string, gone = false) {
    const change = this.changes.settle(id, gone)
    this.stalePlaces(orgId, projectId)
    const p = this.project(orgId, projectId)
    if (p && (!change || openedBy(p, change))) void this.qc.invalidateQueries({ queryKey: issuesKeys.projects(orgId, p.workspaceId) })
  }
  /** The order of the project's issues may have changed (a description or a comment moves the last update, too). */
  stalePlaces(orgId: string, projectId: string) {
    void this.qc.invalidateQueries({ queryKey: ['issues', orgId, 'issueOverview', projectId] })
  }
  /** Like `settled`, for a change taken back: later ones of the same issue may still wait. */
  takenBack(orgId: string, projectId: string, id: string) {
    if (!this.queue.find((e) => e.target === id)) this.settled(orgId, projectId, id)
  }

  /** After an issue's row changed under the server's word, put back what its queued commands changed. */
  reapplyFor(target: string) {
    this.queue.reapply((e) => e.target === target)
  }
  /**
   * After a list or project read, put back what queued commands changed. A
   * description in conflict is left alone: re-running it would rebuild its
   * stale notice and lose a failed or finished "keep as version".
   */
  reapplyOrg(orgId: string) {
    this.queue.reapply((e) => e.orgId === orgId && e.name.startsWith('issues.') && e.name !== 'issues.UpdateDescription')
  }
}

/** What a change adds to the project's open issues: 1, 0 or -1. */
const openedBy = (p: ProjectRow, c: Uncounted) => openOne(p, c.after) - openOne(p, c.before)

/** 1 for an issue that counts as open: there, not refused, and not in a done status. */
function openOne(p: ProjectRow, r: IssueRow | undefined): number {
  return r && !r.failed && p.statuses?.find((s) => s.id === r.statusId)?.category !== 'done' ? 1 : 0
}
