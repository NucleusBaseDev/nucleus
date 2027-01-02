// Workspace activity in the AD-16 data layer (FR-70): the feed a page at a
// time, newest first, per filter set. Entries are read-only; revert goes
// through the history panel's restore.

import { infiniteQueryOptions, useInfiniteQuery } from '@tanstack/react-query'
import { getActivity, type ActivityEntryJSON, type ActivityFilter } from './client'

export const activityKeys = {
  all: (orgId: string) => ['activity', orgId] as const,
  feed: (orgId: string, wsId: string, f: ActivityFilter) => ['activity', orgId, wsId, f] as const,
}

export const activityQuery = (orgId: string, wsId: string, f: ActivityFilter) =>
  infiniteQueryOptions({
    queryKey: activityKeys.feed(orgId, wsId, f),
    queryFn: ({ pageParam, signal }) => getActivity(orgId, wsId, f, pageParam, signal),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last) => last.nextCursor,
    // The feed is a log: reopening it shows what happened since.
    staleTime: 0,
  })

/** The workspace's activity for the filters, a page at a time. */
export function useActivity(orgId: string, wsId: string, f: ActivityFilter) {
  return useInfiniteQuery(activityQuery(orgId, wsId, f))
}

/** The actor's name without the agent's client ("Vipin (Claude Code)" → "Vipin"). */
export function actorName(e: Pick<ActivityEntryJSON, 'actorLabel' | 'actorKind' | 'client'>): string {
  const suffix = e.client ? ` (${e.client})` : ''
  return e.actorKind === 'agent' && suffix && e.actorLabel.endsWith(suffix) ? e.actorLabel.slice(0, -suffix.length) : e.actorLabel
}

/** Time ranges of the time filter. */
export const RANGES = [
  { value: '', name: 'Any time' },
  { value: '1h', name: 'Last hour' },
  { value: '24h', name: 'Last 24 hours' },
  { value: '7d', name: 'Last 7 days' },
  { value: '30d', name: 'Last 30 days' },
] as const

const HOURS: Record<string, number> = { '1h': 1, '24h': 24, '7d': 24 * 7, '30d': 24 * 30 }

/** The since of a range, at the minute (so the query key does not change every render). */
export function sinceOf(range: string, now = Date.now()): string | undefined {
  const h = HOURS[range]
  if (!h) return undefined
  const t = Math.floor((now - h * 3600_000) / 60_000) * 60_000
  return new Date(t).toISOString().replace(/\.\d{3}Z$/, 'Z')
}
