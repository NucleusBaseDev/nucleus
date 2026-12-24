// The project and issue rows of this tab, and the ids in their lists, as the
// query cache holds them (AD-16). Every change to them goes through here, so
// an older answer never replaces a newer row.

import type { QueryClient } from '@tanstack/react-query'
import type { IssueBriefJSON, ProjectJSON } from './client'
import { issuesKeys, type IdList, type IssueRow, type IssuesEvent, type ProjectRow } from './issueRows'
import type { CommandQueue } from './queue'
import type { Signals } from './signals'

/** What a list page or the issue view says about its project. */
type ProjectPart = { project: ProjectJSON } & Pick<ProjectRow, 'statuses' | 'types' | 'labels' | 'members' | 'attributes'>

export class IssueCache {
  private readonly qc: QueryClient
  private readonly queue: CommandQueue
  private readonly signals: Signals<IssuesEvent>
  /** Keys of parents the server named, by issue id; a key never changes. */
  private readonly parentKeys = new Map<string, string>()

  constructor(qc: QueryClient, queue: CommandQueue, signals: Signals<IssuesEvent>) {
    this.qc = qc
    this.queue = queue
    this.signals = signals
  }

  /** Sign-out: the rows go with the query cache, the parents' keys here. */
  clear() {
    this.parentKeys.clear()
  }

  // ---- issues -----------------------------------------------------------------

  issue(orgId: string, id: string) {
    return this.qc.getQueryData<IssueRow>(issuesKeys.issueRow(orgId, id))
  }
  setIssue(orgId: string, row: IssueRow) {
    const current = this.issue(orgId, row.id)
    if (current && current.revision > row.revision) return
    this.qc.setQueryData(issuesKeys.issueRow(orgId, row.id), row)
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
  /** Stores a project's row; what this answer doesn't carry (statuses, types …) stays as it was. */
  setProject(orgId: string, row: ProjectRow) {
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
    this.signals.notify()
  }
  /** Stores the project that came with a list page or an issue. */
  setProjectOf(orgId: string, v: ProjectPart) {
    this.setProject(orgId, { ...v.project, statuses: v.statuses, types: v.types, labels: v.labels, members: v.members, attributes: v.attributes })
  }

  // ---- lists ------------------------------------------------------------------

  listIds(orgId: string, projectId: string) {
    return this.qc.getQueryData<IdList>(issuesKeys.issueList(orgId, projectId))?.ids
  }
  listIncomplete(orgId: string, projectId: string) {
    const list = this.qc.getQueryData<IdList>(issuesKeys.issueList(orgId, projectId))
    return !!list && (list.loaded === false || !!list.nextCursor)
  }
  patchList(orgId: string, projectId: string, fn: (ids: string[]) => string[]) {
    const key = issuesKeys.issueList(orgId, projectId)
    const l = this.qc.getQueryData<IdList>(key)
    this.qc.setQueryData<IdList>(key, l ? { ...l, ids: fn(l.ids) } : { ids: fn([]), loaded: false })
    this.signals.notify()
  }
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
