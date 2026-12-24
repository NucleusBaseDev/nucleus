import { useCallback } from 'react'
import { useIssues, type useIssueList } from '../../../data/issuesHooks'
import type { ListView } from '../../../data/issueView'

/**
 * Loads the list's next page, unless there is none, one is on its way, or the
 * last one failed (Retry is the user's). A new function whenever the list
 * loaded changes, so that effects waiting for more run again.
 */
export function useLoadMore({ orgId, projectId, view, query }: { orgId: string; projectId: string; view: ListView; query: ReturnType<typeof useIssueList>['query'] }) {
  const issues = useIssues()
  const { data, isFetching } = query
  return useCallback(() => {
    if (data?.nextCursor && !data.loadError && !data.loadingMore && !isFetching) void issues.loadMore(orgId, projectId, view)
  }, [data, isFetching, issues, orgId, projectId, view])
}
