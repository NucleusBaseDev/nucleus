// React bindings of the projects and issues data layer. Components read
// server state only through these and the queries in this folder (AD-16).

import { useQueries, useQuery, useQueryClient } from '@tanstack/react-query'
import { useMemo, useSyncExternalStore } from 'react'
import type { Workspace } from './client'
import { groupIssues, issuesKeys, type IssueDetail, type IssueRow, type IssuesData, type ProjectRow } from './issues'
import { kbFor } from './kb'
import { useRow } from './kbHooks'

export function useIssues(): IssuesData {
  return kbFor(useQueryClient()).issues
}

/** Re-renders on every change of the queue or of local issues state. */
export function useIssuesVersion() {
  const qc = useQueryClient()
  const kb = kbFor(qc)
  const a = useSyncExternalStore(
    (fn) => kb.queue.subscribe(fn),
    () => kb.queue.snapshot(),
  )
  const b = useSyncExternalStore(
    (fn) => kb.issues.subscribe(fn),
    () => kb.issues.snapshot(),
  )
  return a + b
}

export const useIssueRow = (orgId: string, id: string | undefined) => useRow<IssueRow>(issuesKeys.issueRow(orgId, id ?? ''))
export const useProjectRow = (orgId: string, id: string | undefined) => useRow<ProjectRow>(issuesKeys.project(orgId, id ?? ''))
export const useIssueDetail = (orgId: string, id: string | undefined) => useRow<IssueDetail>(issuesKeys.issueDetail(orgId, id ?? ''))

/**
 * Re-renders whenever the issues layer writes a cached row or list (it
 * counts its own writes, so nothing scans the cache).
 */
function useOrgIssuesVersion(_orgId: string) {
  const issues = useIssues()
  return useSyncExternalStore(
    (fn) => issues.subscribe(fn),
    () => issues.snapshot(),
  )
}

/** Every project of the org's workspaces (creation order within each workspace). */
export function useOrgProjects(orgId: string, workspaces: Workspace[]) {
  const issues = useIssues()
  const qc = useQueryClient()
  const lists = useQueries({ queries: workspaces.map((w) => issues.projectsQuery(orgId, w.id)) })
  const v = useOrgIssuesVersion(orgId)
  const pending = lists.some((l) => l.isPending)
  const ids = lists.flatMap((l) => l.data?.ids ?? [])
  const key = ids.join(',')
  const projects = useMemo(
    () => (v >= 0 ? key.split(',').filter(Boolean) : []).map((id) => qc.getQueryData<ProjectRow>(issuesKeys.project(orgId, id))).filter((p): p is ProjectRow => !!p),
    [key, v, orgId, qc],
  )
  return { projects, pending }
}

/** A project's issue list as cached rows, grouped for display, with the flat display order (J/K). */
export function useIssueList(orgId: string, projectId: string | undefined) {
  const issues = useIssues()
  const qc = useQueryClient()
  const list = useQuery({ ...issues.issueListQuery(orgId, projectId ?? ''), enabled: !!projectId })
  const v = useOrgIssuesVersion(orgId)
  const project = useProjectRow(orgId, projectId)
  const model = useMemo(() => {
    if (!list.data || !project?.statuses || v < 0) return undefined
    const rows = list.data.ids.map((id) => qc.getQueryData<IssueRow>(issuesKeys.issueRow(orgId, id))).filter((r): r is IssueRow => !!r)
    const groups = groupIssues(project.statuses, rows)
    return { groups, order: groups.flatMap((g) => g.issues.map((i) => i.id)) }
  }, [list.data, project, v, orgId, qc])
  return { query: list, project, model }
}
