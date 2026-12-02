// React bindings of the history data layer (AD-16: components never fetch).

import { useInfiniteQuery, useQuery, useQueryClient } from '@tanstack/react-query'
import { useEffect, useRef } from 'react'
import type { VersionItemKind } from './client'
import type { HistoryData } from './history'
import { kbFor } from './kb'

export function useHistory(): HistoryData {
  return kbFor(useQueryClient()).history
}

/** The item's versions, newest first, a page at a time. */
export function useVersions(orgId: string, kind: VersionItemKind, itemId: string) {
  const h = useHistory()
  const list = useInfiniteQuery(h.versionsQuery(orgId, kind, itemId))
  const head = useQuery({ ...h.versionsHeadQuery(orgId, kind, itemId), enabled: !!list.data })
  const attempted = useRef(0)
  const refreshing = useRef(false)
  const { data, dataUpdatedAt, isFetching } = list
  useEffect(() => {
    const first = data?.pages[0]
    if (!first || !head.data || isFetching || refreshing.current || head.dataUpdatedAt < dataUpdatedAt || attempted.current === head.dataUpdatedAt) return
    const ids = (page: typeof first) => page.versions.map((v) => v.id).join('\0')
    if (ids(first) !== ids(head.data) || first.nextCursor !== head.data.nextCursor) {
      attempted.current = head.dataUpdatedAt
      refreshing.current = true
      void h.refreshLoadedVersions(orgId, kind, itemId, head.data).catch(() => undefined).finally(() => { refreshing.current = false })
    }
  }, [head.data, head.dataUpdatedAt, data, dataUpdatedAt, isFetching, h, orgId, kind, itemId])
  return list
}

/** One version's snapshot, for preview. */
export function useVersion(orgId: string, kind: VersionItemKind, itemId: string, versionId: string) {
  const h = useHistory()
  return useQuery(h.versionQuery(orgId, kind, itemId, versionId))
}
