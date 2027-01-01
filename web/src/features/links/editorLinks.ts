import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { useMemo } from 'react'
import type { IssueTitleJSON, PageSummaryJSON, TitlesJSON } from '../../data/client'
import { issuesKeys, type IssueRow } from '../../data/issues'
import { kbFor } from '../../data/kb'
import { filterIssues, filterPages, linksKeys, treeHeadings } from '../../data/links'
import { useIndexedIssue, useIndexedPage, useTitleIndex, type TitleIndex } from '../../data/linksHooks'
import type { EditorLinks, LinkIssue, LinkPage, LinkTarget } from '../../editor/links'
import { announce } from '../../ui/announce'
import { suggestionFinder } from './suggestions'

const toPage = (p: PageSummaryJSON): LinkPage => ({ id: p.id, name: p.name, path: p.path })

function toIssue(i: IssueTitleJSON, index: TitleIndex | undefined): LinkIssue {
  return {
    id: i.id,
    key: i.key,
    title: i.title,
    category: i.statusCategory,
    statusName: i.statusName,
    projectName: index?.projects.get(i.projectId)?.name ?? '',
  }
}

/** Opens a link target: a page (scrolled to a heading for a section link) or an issue by its key. */
export function useOpenLink(orgId: string) {
  const navigate = useNavigate()
  const qc = useQueryClient()
  return useMemo(
    () => (t: LinkTarget) => {
      if (t.kind === 'page') {
        void navigate({ to: '/o/$orgId/page/$pageId', params: { orgId, pageId: t.id }, search: t.blockId ? { heading: t.blockId } : {} })
        return
      }
      const known = () =>
        qc.getQueryData<TitlesJSON>(linksKeys.titles(orgId))?.issues.find((i) => i.id === t.id)?.key ??
        qc.getQueryData<IssueRow>(issuesKeys.issueRow(orgId, t.id))?.key ??
        undefined
      const go = (key: string | undefined) => {
        if (key) void navigate({ to: '/o/$orgId/issue/$issueKey', params: { orgId, issueKey: key } })
        else announce('Couldn’t open that issue. It’s gone or you don’t have access.', 'assertive')
      }
      const key = known()
      if (key) return go(key)
      // Not known here yet (made in another tab): read the index again.
      void qc
        .fetchQuery({ ...kbFor(qc).links.titlesQuery(orgId), staleTime: 0 })
        .then(() => go(known()), () => go(undefined))
    },
    [navigate, qc, orgId],
  )
}

/**
 * The editor's links for an organization (story 8): chips and pickers read
 * the title index (with this tab's cached rows on top), headings come from
 * the page read, and opening a target navigates. `openItemId` is the page or
 * issue being written, for the suggestions.
 */
export function useEditorLinksFor(orgId: string, openItemId?: string): EditorLinks {
  const qc = useQueryClient()
  const open = useOpenLink(orgId)
  return useMemo<EditorLinks>(
    () => ({
      usePage(id) {
        const index = useTitleIndex(orgId)
        const p = useIndexedPage(orgId, index, id)
        return p ? toPage(p) : p
      },
      useIssue(id) {
        const index = useTitleIndex(orgId)
        const i = useIndexedIssue(orgId, index, id)
        return i ? toIssue(i, index) : i
      },
      useHeading(pageId, blockId) {
        const q = useQuery({
          ...kbFor(qc).pageQuery(orgId, pageId),
          enabled: !!blockId,
          select: (c) => treeHeadings(c.content).find((h) => h.id === blockId) ?? null,
        })
        return blockId ? (q.isError ? null : q.data) : undefined
      },
      usePages(query) {
        const index = useTitleIndex(orgId)
        return useMemo(() => (index ? filterPages(index.pageList, query).map(toPage) : undefined), [index, query])
      },
      useIssues(query) {
        const index = useTitleIndex(orgId)
        return useMemo(() => (index ? filterIssues(index.issueList, query).map((i) => toIssue(i, index)) : undefined), [index, query])
      },
      useSuggestions() {
        const index = useTitleIndex(orgId)
        return useMemo(() => suggestionFinder(orgId, index, openItemId, { page: toPage, issue: (i) => toIssue(i, index) }), [index])
      },
      async headings(pageId) {
        const c = await qc.fetchQuery(kbFor(qc).pageQuery(orgId, pageId))
        return treeHeadings(c.content)
      },
      open,
    }),
    [orgId, openItemId, qc, open],
  )
}
