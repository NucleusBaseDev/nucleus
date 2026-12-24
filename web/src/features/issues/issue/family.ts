import type { IssueRef, IssueRow, IssuesData } from '../../../data/issues'
import { descendantIds, mergeSubIssues, parentChoices, type SubIssueRow } from '../hierarchy'

export type ParentName = { key: string; title: string }

export type IssueFamily = {
  subs: SubIssueRow[]
  /** The sub-issues at every depth, or null while the project's list isn't complete. */
  descendants: IssueRow[] | null
  parent: ParentName | undefined
  /** The parent picker's choices. */
  parentOptions: { value: string; name: string }[]
}

/**
 * The issue's parent and sub-issues: from the issue's own read (`server`,
 * complete in any project), with this tab's creates and moves on top. `rows`
 * are the project's issues, and `complete` whether that is all of them.
 */
export function issueFamily({ issues, orgId, issue, server, rows, complete }: {
  issues: Pick<IssuesData, 'issue'>
  orgId: string
  issue: IssueRow
  server?: IssueRef
  rows: IssueRow[]
  complete: boolean
}): IssueFamily {
  const below = descendantIds(rows, issue.id)
  const parentRow = issue.parentId ? issues.issue(orgId, issue.parentId) : undefined
  const serverParent = server?.parent && server.parent.id === issue.parentId ? server.parent : undefined
  return {
    subs: mergeSubIssues(server?.subIssues ?? [], rows, issue.id, (id) => issues.issue(orgId, id)),
    descendants: complete ? rows.filter((r) => below.has(r.id) && !r.failed) : null,
    parent: parentRow?.key ? { key: parentRow.key, title: parentRow.title } : serverParent ? { key: serverParent.key, title: serverParent.title } : undefined,
    parentOptions: [
      { value: '', name: 'No parent' },
      ...parentChoices(rows, issue.id).map((r) => ({ value: r.id, name: `${r.key} ${r.title}` })),
    ],
  }
}
