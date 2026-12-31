import { useEffect, useRef } from 'react'
import { isIncomplete, type IssueRow } from '../../../data/issues'
import { useIssueList, useIssues } from '../../../data/issuesHooks'

type IssueListQuery = ReturnType<typeof useIssueList>['query']

/** The project's issues, unfiltered: sub-issues, the parent picker and the trash question read them. */
export function useProjectIssues(orgId: string, projectId: string) {
  const issues = useIssues()
  const { model, query } = useIssueList(orgId, projectId)
  const rows = (model?.order ?? []).map((id) => issues.issue(orgId, id)).filter((r): r is IssueRow => !!r)
  const complete = !!query.data && !isIncomplete(query.data)
  return { query, rows, complete }
}

/** The waits before a page that failed to load is asked for again; then it stays missing until the issue is opened again. */
const RETRY_MS = [5_000, 15_000, 60_000]

/** Loads all pages of the project's issues: the parent picker and the trash question need them. */
export function useLoadRemainingPages(orgId: string, projectId: string, query: IssueListQuery) {
  const issues = useIssues()
  const failures = useRef(0)
  const { data, isError, isFetching, refetch } = query
  useEffect(() => {
    if (isFetching || data?.loadingMore) return
    const first = isError && !data?.loaded
    if (!first && !data?.nextCursor) return
    const load = () => void (first ? refetch() : issues.loadMore(orgId, projectId))
    if (!first && !data?.loadError) {
      failures.current = 0
      load()
      return
    }
    const wait = RETRY_MS[failures.current]
    if (wait === undefined) return
    const timer = setTimeout(() => {
      failures.current++
      load()
    }, wait)
    return () => clearTimeout(timer)
  }, [data, isError, isFetching, refetch, issues, orgId, projectId])
}
