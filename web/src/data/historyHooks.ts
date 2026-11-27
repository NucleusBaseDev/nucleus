// React bindings of the history data layer (AD-16: components never fetch).

import { useInfiniteQuery, useQuery, useQueryClient } from '@tanstack/react-query'
import type { VersionItemKind } from './client'
import type { HistoryData } from './history'
import { kbFor } from './kb'

export function useHistory(): HistoryData {
  return kbFor(useQueryClient()).history
}

/** The item's versions, newest first, a page at a time. */
export function useVersions(orgId: string, kind: VersionItemKind, itemId: string) {
  const h = useHistory()
  return useInfiniteQuery(h.versionsQuery(orgId, kind, itemId))
}

/** One version's snapshot, for preview. */
export function useVersion(orgId: string, kind: VersionItemKind, itemId: string, versionId: string) {
  const h = useHistory()
  return useQuery(h.versionQuery(orgId, kind, itemId, versionId))
}
