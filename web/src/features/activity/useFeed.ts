import { useMemo } from 'react'
import { useActivity } from '../../data/activity'
import { useKbContext } from '../../data/kbContext'
import { useServerFilter, type ActivityChoice } from './filters'

/** The workspace's activity for the chosen filters, newest first, as far as it is loaded. */
export function useFeed(choice: ActivityChoice) {
  const { orgId, ws } = useKbContext()
  const query = useActivity(orgId, ws.id, useServerFilter(choice))
  const entries = useMemo(() => query.data?.pages.flatMap((p) => p.entries) ?? [], [query.data])
  return { query, entries }
}

export type Feed = ReturnType<typeof useFeed>
