import { useQuery } from '@tanstack/react-query'
import { useEffect } from 'react'
import { useIssueDetail, useIssueRow, useIssues, useProjectRow } from '../../../data/issuesHooks'

/** Reads the issue with this key: the server's answer (`ref`), and the issue and its project from the cache it fills. */
export function useOpenIssue(orgId: string, issueKey: string) {
  const issues = useIssues()
  const ref = useQuery(issues.issueByKeyQuery(orgId, issueKey))
  const row = useIssueRow(orgId, ref.data?.id)
  const project = useProjectRow(orgId, ref.data?.projectId)
  const detail = useIssueDetail(orgId, ref.data?.id)
  // The key is known but the description is not cached (evicted): read it again.
  const refetch = ref.refetch
  const missing = !!ref.data && !detail && !ref.isFetching
  useEffect(() => {
    if (missing) void refetch()
  }, [missing, refetch])
  return { ref, row, project }
}
