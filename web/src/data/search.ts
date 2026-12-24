import { keepPreviousData, useQuery } from '@tanstack/react-query'
import type { SearchKind, SearchResult, SearchResults } from './api.gen'
import { getJSON } from './client'

export type { SearchResult, SearchSegment } from './api.gen'

/** The filters of a search (FR-53): workspaces, projects, and pages or issues only. */
export type SearchFilters = { workspaces?: string[]; projects?: string[]; kind?: SearchKind }

export function searchPath(orgId: string, q: string, f: SearchFilters = {}): string {
  const p = new URLSearchParams({ q })
  for (const w of f.workspaces ?? []) p.append('workspace', w)
  for (const pr of f.projects ?? []) p.append('project', pr)
  if (f.kind) p.set('kind', f.kind)
  return `/api/v1/o/${encodeURIComponent(orgId)}/search?${p}`
}

export const searchKey = (orgId: string, q: string, f: SearchFilters) =>
  ['search', orgId, q, f.workspaces ?? [], f.projects ?? [], f.kind ?? ''] as const

/**
 * Searches the organization as the query settles: an empty query asks
 * nothing. The previous results stay shown while the next ones load, so the
 * list doesn't flash empty between keystrokes.
 */
export function useSearch(orgId: string, q: string, f: SearchFilters) {
  const query = q.trim()
  return useQuery<SearchResult[]>({
    queryKey: searchKey(orgId, query, f),
    queryFn: ({ signal }) => getJSON<SearchResults>(searchPath(orgId, query, f), signal).then((r) => r.results),
    enabled: !!orgId && query !== '',
    placeholderData: keepPreviousData,
    staleTime: 10_000,
  })
}
