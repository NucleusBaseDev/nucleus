import { useQuery } from '@tanstack/react-query'
import type { StatusJSON } from '../../data/client'
import type { IssueRow, IssuesData } from '../../data/issues'
import { useIssues, useIssuesVersion, useOrgProjects } from '../../data/issuesHooks'
import { useSession } from '../../data/queries'
import { getToday, type TodayPage } from '../../data/today'
import { useKbContext } from '../../data/kbContext'

/** Today's server list for a workspace ('' for every workspace), shared by the screen and the rail's count. */
export function useTodayQuery(orgId: string, workspaceId: string, issues: IssuesData, light = false, enabled = true) {
  return useQuery<TodayPage>({
    queryKey: ['today', orgId, workspaceId],
    enabled,
    // Ask the server for its calendar date; the browser's zone may differ.
    // The rail's count observes lightly (every 5 minutes, no focus refetch, no retry loop);
    // the screen's own observer keeps the one-minute cadence while it is open.
    refetchInterval: (q) => Math.max(1, Math.min(light ? 300_000 : 60_000, q.state.data?.rolloverInMs ?? 60_000)),
    refetchOnWindowFocus: light ? false : 'always',
    retry: light ? false : 1,
    queryFn: async ({ signal }) => {
      const result = await getToday(orgId, workspaceId, signal)
      issues.applyToday(orgId, result.items)
      return result
    },
  })
}

/** Whether an issue belongs on Today: the user's, not done, due today or earlier. */
export function onToday(issue: IssueRow, statuses: StatusJSON[], userId: string | undefined, today: string | undefined) {
  const current = statuses.find((s) => s.id === issue.statusId)
  return current?.category !== 'done' && issue.assigneeId === userId && !!issue.dueDate && (!today || issue.dueDate <= today)
}

/**
 * The number of issues Today shows for this workspace (FEN-177), as the screen
 * counts them: the server's rows with this tab's changes applied, plus the
 * user's pending creates that are due.
 */
export function useTodayCount(onScreen: boolean): number | undefined {
  const { orgId, org, ws, todayAll = false } = useKbContext()
  const issues = useIssues()
  useIssuesVersion()
  const userId = useSession().data?.user?.id
  // While Today is open its screen owns the fetching; the rail observes its cache.
  const query = useTodayQuery(orgId, todayAll ? '' : ws.id, issues, true, !onScreen)
  const { projects } = useOrgProjects(orgId, org.workspaces)
  if (!query.data) return undefined
  const today = query.data.today
  const seen = new Set<string>()
  let n = 0
  for (const item of query.data.items) {
    const issue = issues.issue(orgId, item.issue.id) ?? item.issue
    seen.add(issue.id)
    if (onToday(issue, item.statuses, userId, today)) n++
  }
  for (const project of projects) {
    if (!todayAll && project.workspaceId !== ws.id) continue
    for (const id of issues.listIds(orgId, project.id) ?? []) {
      if (seen.has(id)) continue
      const issue = issues.issue(orgId, id)
      if (issue && (issue.pending || issue.failed) && onToday(issue, project.statuses ?? [], userId, today)) n++
    }
  }
  // Pending creates whose project is unavailable are also displayed on Today.
  n += issues.pendingToday(orgId).filter((entry) =>
    (todayAll || entry.meta?.todayWorkspaceId === ws.id) && !seen.has(entry.target) &&
    !projects.some((p) => p.id === entry.payload.projectId),
  ).length
  return n
}
