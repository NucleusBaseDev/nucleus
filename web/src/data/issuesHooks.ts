// React bindings of the projects and issues data layer. Components read
// server state only through these and the queries in this folder (AD-16).

import { useQueries, useQuery, useQueryClient } from '@tanstack/react-query'
import { useEffect, useMemo, useSyncExternalStore } from 'react'
import type { Workspace } from './client'
import { isIncomplete, issuesKeys, type IdList, type IssueDetail, type IssuePlace, type IssueRow, type IssuesData, type ProjectRow } from './issues'
import { nestedOrder } from './issueNesting'
import { arrange, compareIssues, DEFAULT_VIEW, groupValues, localDate, matchesView, sanitizeView, viewKey, viewOrder, type ListView } from './issueView'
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

/**
 * Reads the statuses, types and labels of the projects that a place shows a few
 * issues of, and returns each as this tab has it: until its answer comes,
 * without them unless another screen brought them.
 */
export function useProjectCatalogs(orgId: string, projectIds: string[]): (projectId: string) => ProjectRow | undefined {
  const issues = useIssues()
  useQueries({ queries: [...new Set(projectIds)].filter(Boolean).map((id) => issues.catalogQuery(orgId, id)) })
  useOrgIssuesVersion(orgId)
  return (projectId) => issues.project(orgId, projectId)
}

/**
 * A project's issue list in a view (FR-46, FR-47) as cached rows, filtered,
 * sorted and grouped for display, with the display order (J/K) of the list,
 * where sub-issues follow their parent, and of the board, where they don't. The
 * view's server list gives the pages; this tab's creates and changes (rows of
 * the project's plain list) are merged in with the same rules, so they land
 * in place at once. While the server has more pages, rows past the last one
 * it sent wait for the next page.
 */
export function useIssueList(orgId: string, projectId: string | undefined, view: ListView = DEFAULT_VIEW) {
  const issues = useIssues()
  const qc = useQueryClient()
  const project = useProjectRow(orgId, projectId)
  // Filter values the project no longer has are dropped before asking the server. Kept by value, so an
  // unchanged view (or catalog) keeps one object across renders.
  const catalog = project ? JSON.stringify([project.statuses?.map((x) => x.id), project.types?.map((x) => x.id), project.labels?.map((x) => x.id), project.members?.map((x) => x.userId), project.deactivatedMembers?.map((x) => x.userId)]) : ''
  const viewJSON = JSON.stringify(view)
  const hasProject = !!project
  // eslint-disable-next-line react-hooks/exhaustive-deps
  const shown = useMemo(() => (project ? sanitizeView(view, project) : view), [viewJSON, catalog, hasProject])
  const k = viewKey(shown)
  const all = useQuery({ ...issues.issueListQuery(orgId, projectId ?? ''), enabled: !!projectId })
  const filtered = useQuery({ ...issues.issueListQuery(orgId, projectId ?? '', shown), enabled: !!projectId && k !== 'all' && !!project?.statuses })
  const list = k === 'all' ? all : filtered
  const v = useOrgIssuesVersion(orgId)
  const model = useMemo(() => {
    if (!list.data || !project?.statuses || v < 0) return undefined
    const read = (ids: string[]) => ids.map((id) => qc.getQueryData<IssueRow>(issuesKeys.issueRow(orgId, id))).filter((r): r is IssueRow => !!r)
    const server = read(list.data.ids)
    const today = localDate()
    let rows = server
    if (k !== 'all') {
      const known = new Set(list.data.ids)
      const local = read((all.data?.ids ?? []).filter((id) => !known.has(id)))
      rows = [...server, ...local]
      if (list.data.nextCursor) {
        // Past the server's last row, only the next page can say what comes.
        const cmp = compareIssues(shown, project)
        const last = server.filter((r) => matchesView(r, shown, project, today)).sort(cmp).at(-1)
        rows = rows.filter((r) => known.has(r.id) || (!!last && cmp(r, last) <= 0))
      }
    }
    const groups = arrange(project, rows, shown, today)
    return { groups, order: nestedOrder(groups), boardOrder: viewOrder(groups) }
  }, [list.data, all.data, project, v, orgId, qc, k, shown])
  return { query: list as typeof all, project, model, view: shown }
}

/**
 * The count of each group ('' is the only one without grouping) of a view whose list isn't all loaded:
 * the server's, with this tab's changes since on top. Undefined for a loaded list: its rows count.
 */
export function useGroupCounts(orgId: string, projectId: string, view: ListView, list: IdList | undefined) {
  const issues = useIssues()
  const project = useProjectRow(orgId, projectId)
  const incomplete = !!list?.loaded && isIncomplete(list)
  const overview = useQuery({ ...issues.overviewQuery(orgId, projectId, view), enabled: incomplete }).data
  const v = useOrgIssuesVersion(orgId)
  return useMemo(() => {
    if (!incomplete || !project || v < 0) return undefined
    const none = view.group === 'none'
    // The list's pages bring the counts too, except for the one group without grouping.
    const own = list.groups ? { groups: list.groups, countedAt: list.countedAt ?? 0 } : undefined
    const read = overview && { groups: none ? [{ value: '', count: overview.total }] : (overview.groups ?? []), countedAt: overview.countedAt }
    const base = own && read ? (own.countedAt > read.countedAt ? own : read) : (read ?? own)
    if (!base) return undefined
    const today = localDate()
    const values = (r: IssueRow | undefined) => (!r || !matchesView(r, view, project, today) ? [] : none ? [''] : groupValues(r, view.group))
    const out = new Map(base.groups.map((g) => [g.value, g.count]))
    for (const c of issues.changesSince(projectId, base.countedAt)) {
      for (const x of values(c.before)) out.set(x, Math.max(0, (out.get(x) ?? 0) - 1))
      for (const x of values(c.after)) out.set(x, (out.get(x) ?? 0) + 1)
    }
    return out
  }, [incomplete, project, v, view, list, overview, issues, projectId])
}

/** Where an issue stands in a view, from the server: for a list that isn't all loaded (`enabled`). Its neighbours' places are read ahead. */
export function useIssuePlace(orgId: string, projectId: string, view: ListView, { issueId, layout }: IssuePlace, enabled: boolean) {
  const issues = useIssues()
  const qc = useQueryClient()
  const place = useQuery({ ...issues.overviewQuery(orgId, projectId, view, { issueId, layout }), enabled })
  const { previous, next } = place.data ?? {}
  useEffect(() => {
    if (!enabled) return
    for (const near of [previous, next]) if (near) void qc.prefetchQuery(issues.overviewQuery(orgId, projectId, view, { issueId: near.id, layout }))
  }, [enabled, previous, next, issues, qc, orgId, projectId, view, layout])
  return place
}
