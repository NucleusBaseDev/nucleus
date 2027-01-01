// The groups of Today as this tab shows them: the server's, with what this tab
// changed since on top, so that an issue leaves its group or moves to another
// at once. An issue is in the first group that fits, by the server's own rule.

import type { StatusJSON, TodayChange, TodayPage, TodayWorkspace } from './api.gen'
import type { Uncounted } from './issueChanges'
import type { IssueRow, ProjectRow } from './issues'

/** An issue on Today with what its row shows around it. */
export type TodayIssue = {
  workspace: TodayWorkspace
  project: ProjectRow
  statuses: StatusJSON[]
  issue: IssueRow
  /** When it came into its status, under Needs you; left out while only this tab knows that it did. */
  since?: string
}

/** A changed page, or a changed issue with its row. */
export type TodayChanged = { change: TodayChange; item?: TodayIssue }

/** `count` is the whole group's, and `more` says that the server has items which are not here. */
type Group<T> = { items: T[]; count: number; more: boolean }

export type TodayGroups = {
  /** Overdue first. */
  due: TodayIssue[]
  needsYou: Group<TodayIssue>
  agentsAtWork: Group<TodayIssue>
  changed: Group<TodayChanged> & { partial: boolean; since?: string }
}

type IssueGroup = 'due' | 'needsYou' | 'agentsAtWork'

/** Who looks, and this tab's rows. */
export type TodayViewer = {
  userId: string | undefined
  /** Whether they can edit the project; undefined while that isn't known. */
  canEdit: (project: ProjectRow) => boolean | undefined
  issue: (id: string) => IssueRow | undefined
  project: (id: string) => ProjectRow | undefined
}

/** This tab's issues that the read may not have: not saved yet, or changed since it started. */
export type LocalIssue = { item: TodayIssue; before?: Uncounted['before'] }

/**
 * The first group of Today that an open issue fits. `served` is the group the
 * server put it in, which stands while the viewer's role isn't known.
 */
export function groupOf({ issue, statuses, project }: Pick<TodayIssue, 'issue' | 'statuses' | 'project'>, viewer: TodayViewer, today: string | undefined, served?: IssueGroup): IssueGroup | undefined {
  const status = statuses.find((s) => s.id === issue.statusId)
  if (status?.category === 'done') return undefined
  const own = !!viewer.userId && issue.assigneeId === viewer.userId
  if (own && issue.dueDate && (!today || issue.dueDate <= today)) return 'due'
  if (status?.waitsForPerson && (own || (!issue.assigneeId && (viewer.canEdit(project) ?? served === 'needsYou')))) return 'needsYou'
  return issue.claim ? 'agentsAtWork' : undefined
}

const claimedAt = (i: TodayIssue) => Date.parse(i.issue.claim?.claimedAt ?? '') || 0

export function groupToday(read: TodayPage | undefined, local: LocalIssue[], viewer: TodayViewer): TodayGroups {
  const today = read?.today
  const groups: Record<IssueGroup, TodayIssue[]> = { due: [], needsYou: [], agentsAtWork: [] }
  /** Issues that came to a group here, less those that left it. */
  const moved = { due: 0, needsYou: 0, agentsAtWork: 0, changed: 0 }
  const seen = new Set<string>()
  const current = (served: { workspace: TodayWorkspace; project: ProjectRow; statuses: StatusJSON[]; issue: IssueRow; since?: string }): TodayIssue => {
    const issue = viewer.issue(served.issue.id) ?? served.issue
    const project = viewer.project(served.project.id) ?? served.project
    const since = issue.statusId === served.issue.statusId ? served.since : undefined
    return { workspace: served.workspace, project, statuses: project.statuses ?? served.statuses, issue, since }
  }
  const place = (item: TodayIssue, from?: IssueGroup | 'changed') => {
    seen.add(item.issue.id)
    const to = groupOf(item, viewer, today, from === 'changed' ? undefined : from)
    if (to !== from) {
      if (from) moved[from]--
      if (to) moved[to]++
    }
    // What came to a group just now is its newest.
    if (to && to !== from) groups[to].unshift(item)
    else if (to) groups[to].push(item)
    return to
  }

  const changed: TodayChanged[] = []
  for (const from of ['due', 'needsYou', 'agentsAtWork'] as const) {
    for (const served of (from === 'due' ? read?.items : read?.[from]?.items) ?? []) {
      // Pages are read one after the other: an issue that moved between two of them is in both.
      if (seen.has(served.issue.id)) moved[from]--
      else place(current(served), from)
    }
  }
  for (const change of read?.changed?.items ?? []) {
    if (!change.issue) changed.push({ change })
    else if (seen.has(change.issue.issue.id)) moved.changed--
    else {
      const item = current(change.issue)
      const to = groupOf(item, viewer, today)
      if (to) place(item, 'changed')
      else {
        seen.add(item.issue.id)
        changed.push({ change, item })
      }
    }
  }
  for (const { item, before } of local) {
    if (seen.has(item.issue.id)) continue
    const from = before && groupOf({ ...item, issue: before }, viewer, today)
    const to = groupOf(item, viewer, today)
    // On a page of the group that isn't loaded: the count has it, and its place is there.
    const counted = from && from !== 'due' && !!read?.[from]?.nextCursor
    if (counted && from === to) continue
    if (counted) moved[from]--
    place(item)
  }

  groups.due.sort((a, b) => (a.issue.dueDate ?? '').localeCompare(b.issue.dueDate ?? '') || a.issue.id.localeCompare(b.issue.id))
  groups.agentsAtWork.sort((a, b) => claimedAt(b) - claimedAt(a))
  const group = <T>(name: 'needsYou' | 'agentsAtWork' | 'changed', items: T[]): Group<T> =>
    ({ items, count: Math.max(items.length, (read?.[name]?.count ?? 0) + moved[name]), more: !!read?.[name]?.nextCursor })
  return {
    due: groups.due,
    needsYou: group('needsYou', groups.needsYou),
    agentsAtWork: group('agentsAtWork', groups.agentsAtWork),
    changed: { ...group('changed', changed), partial: !!read?.changed?.partial, since: read?.changed?.since },
  }
}
