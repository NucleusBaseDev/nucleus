import { useEffect } from 'react'
import type { IssueRow } from '../../../data/issues'
import type { ListView } from '../../../data/issueView'
import { useIssueList, useIssues } from '../../../data/issuesHooks'

export type IssueListQuery = ReturnType<typeof useIssueList>['query']

/** The project's issues, unfiltered: sub-issues, the parent picker and the trash question read them. */
export function useProjectIssues(orgId: string, projectId: string) {
  const issues = useIssues()
  const { model, query } = useIssueList(orgId, projectId)
  const rows = (model?.order ?? []).map((id) => issues.issue(orgId, id)).filter((r): r is IssueRow => !!r)
  const complete = !!query.data && query.data.loaded !== false && !query.data.nextCursor
  return { query, rows, complete }
}

/**
 * Loads a list's remaining pages. A deep link may point past the first page,
 * and stepping to the next or previous issue needs the order of every row.
 * `view` is the list's view, when it is not the plain one.
 */
export function useLoadRemainingPages(orgId: string, projectId: string, query: IssueListQuery, view?: ListView) {
  const issues = useIssues()
  useEffect(() => {
    if (!query.data?.nextCursor || query.isFetching || query.data.loadingMore || query.data.loadError) return
    if (view) void issues.loadMore(orgId, projectId, view)
    else void issues.loadMore(orgId, projectId)
  }, [query.data, query.isFetching, issues, orgId, projectId, view])
}
