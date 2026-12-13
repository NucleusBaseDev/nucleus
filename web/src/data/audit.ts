import { useQuery } from '@tanstack/react-query'
import { getJSON } from './client'

export type AuditEvent = {
  id: string
  kind: string
  at: string
  actor?: string
  actorKind: string
  targetKind: string
  targetId?: string
  name?: string
  username?: string
  orgId?: string
  role?: string
  via?: string
  setting?: string
}

type AuditPage = { events: AuditEvent[]; nextCursor?: string }

export function useAudit(rootId: string | undefined, cursor: string) {
  return useQuery({
    queryKey: ['audit', rootId, cursor],
    queryFn: ({ signal }) => getJSON<AuditPage>('/api/v1/audit' + (cursor ? '?cursor=' + encodeURIComponent(cursor) : ''), signal),
    enabled: !!rootId,
    retry: false,
    gcTime: 0,
  })
}
