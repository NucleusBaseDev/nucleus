import { useQuery } from '@tanstack/react-query'
import type { AuditPage } from './api.gen'
import { getJSON } from './client'

export type { AuditEvent } from './api.gen'

export function useAudit(rootId: string | undefined, cursor: string) {
  return useQuery({
    queryKey: ['audit', rootId, cursor],
    queryFn: ({ signal }) => getJSON<AuditPage>('/api/v1/audit' + (cursor ? '?cursor=' + encodeURIComponent(cursor) : ''), signal),
    enabled: !!rootId,
    retry: false,
    gcTime: 0,
  })
}
