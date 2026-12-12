// React bindings of the links data layer. Components read server state only
// through these and the queries in this folder (AD-16).

import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useEffect, useMemo } from 'react'
import type { IssueTitleJSON, PageSummaryJSON, ProjectSummaryJSON, TitlesJSON } from './client'
import { issuesKeys, type IssueRow, type ProjectRow } from './issues'
import { kbFor, kbKeys, type PageMetaRow } from './kb'
import { useRow } from './kbHooks'
import { linksKeys, type LinksData } from './links'

export function useLinks(): LinksData {
  return kbFor(useQueryClient()).links
}

export type TitleIndex = {
  pages: Map<string, PageSummaryJSON>
  issues: Map<string, IssueTitleJSON>
  projects: Map<string, ProjectSummaryJSON>
  pageList: PageSummaryJSON[]
  issueList: IssueTitleJSON[]
}

/**
 * The title index for the command palette (FR-54): read only while `open`,
 * and again on opening once it is stale. When access is read again and has
 * changed (a role granted or revoked), the index is dropped and read anew,
 * so the palette never offers what the user can no longer open.
 */
export function usePaletteTitles(orgId: string, open: boolean): TitlesJSON | undefined {
  const links = useLinks()
  const qc = useQueryClient()
  useEffect(() => {
    let seen = qc.getQueryData(['access', orgId])
    return qc.getQueryCache().subscribe((ev) => {
      if (ev.type !== 'updated' || ev.action.type !== 'success') return
      const [kind, id] = ev.query.queryKey
      if (kind !== 'access' || id !== orgId) return
      const data = ev.query.state.data
      const before = seen
      seen = data
      // Unchanged access keeps its object (structural sharing): nothing to drop.
      if (before !== undefined && before !== data) void qc.resetQueries({ queryKey: linksKeys.titles(orgId), exact: true })
    })
  }, [qc, orgId])
  return useQuery({ ...links.titlesQuery(orgId), enabled: open && !!orgId }).data
}

/** The org's title index as maps by id; undefined while it first loads. */
export function useTitleIndex(orgId: string): TitleIndex | undefined {
  const links = useLinks()
  const q = useQuery(links.titlesQuery(orgId))
  return useMemo(() => {
    if (!q.data) return undefined
    return {
      pages: new Map(q.data.pages.map((p) => [p.id, p])),
      issues: new Map(q.data.issues.map((i) => [i.id, i])),
      projects: new Map(q.data.projects.map((p) => [p.id, p])),
      pageList: q.data.pages,
      issueList: q.data.issues,
    }
  }, [q.data])
}

/**
 * One page of the index for a chip, preferring this tab's cached row (its
 * optimistic rename shows at once). undefined while the index loads, null
 * when the page is missing or not accessible.
 */
export function useIndexedPage(orgId: string, index: TitleIndex | undefined, pageId: string): PageSummaryJSON | null | undefined {
  const row = useRow<PageMetaRow>(kbKeys.pageMeta(orgId, pageId))
  const entry = index?.pages.get(pageId)
  if (entry) return row && !row.failed ? { ...entry, name: row.name } : entry
  // Created in this tab and not in the index yet.
  if (row && !row.failed) return { id: pageId, name: row.name, path: '', workspaceId: row.workspaceId, folderId: row.folderId }
  if (!index) return undefined
  return null
}

// Ids missing from the index that made it refetch once (an issue or page made in another tab since).
const refetched = new Set<string>()

/**
 * One issue of the index for a chip, preferring this tab's cached row and
 * its project's statuses (status changes show at once); an issue cached in
 * this tab but not in the index yet shows from its row. An id in neither
 * refetches the index once.
 */
export function useIndexedIssue(orgId: string, index: TitleIndex | undefined, issueId: string): IssueTitleJSON | null | undefined {
  const qc = useQueryClient()
  const row = useRow<IssueRow>(issuesKeys.issueRow(orgId, issueId))
  const project = useRow<ProjectRow>(issuesKeys.project(orgId, row?.projectId ?? ''))
  const entry = index?.issues.get(issueId)
  const usable = !!row && !row.failed && !!row.key
  const absent = !!index && !entry && !usable
  useEffect(() => {
    if (!absent || refetched.has(issueId)) return
    refetched.add(issueId)
    void qc.invalidateQueries({ queryKey: linksKeys.titles(orgId) })
  }, [absent, issueId, orgId, qc])
  if (!entry && !usable) return index ? null : undefined
  if (!usable) return entry
  const status = project?.statuses?.find((s) => s.id === row.statusId)
  return {
    id: issueId,
    key: row.key!,
    projectId: row.projectId,
    title: row.title,
    statusCategory: status?.category ?? entry?.statusCategory ?? 'unstarted',
    statusName: status?.name ?? entry?.statusName ?? '',
  }
}

export const useBacklinks = (orgId: string, pageId: string, enabled = true) => useQuery({ ...useLinks().backlinksQuery(orgId, pageId), enabled })
export const useIssueLinks = (orgId: string, issueId: string) => useQuery(useLinks().issueLinksQuery(orgId, issueId))
