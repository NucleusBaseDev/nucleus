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

const FIELD_WORDS: Record<string, string> = {
  name: 'name',
  folder: 'location',
  content: 'content',
  purpose: 'purpose',
  template: 'template setting',
  tag: 'tag',
  title: 'title',
  description: 'description',
  status: 'status',
  type: 'type',
  priority: 'priority',
  assignee: 'assignee',
  dueDate: 'due date',
  parent: 'parent',
  claim: 'claim',
  choicesDone: 'choices',
  rank: 'place',
  links: 'links',
  version: 'version',
  statuses: 'statuses',
  types: 'issue types',
  labels: 'labels',
  comments: 'comments',
  custom: 'custom attributes',
}

/** The entry's verb phrase: "created", "trashed", "updated the status", "restored a version". */
export function verb(e: Pick<ActivityEntryJSON, 'action' | 'command' | 'changedFields' | 'changes'>): string {
  if (e.action === 'create') return 'created'
  if (e.action === 'trash') return 'moved to the trash'
  if (e.command === 'history.RestoreVersion') return 'restored a version of'
  if (e.command === 'history.RestoreItem' || e.command === 'history.RestoreWorkspaceItem') return 'restored from the trash'
  if (e.command === 'kb.MovePage' || e.command === 'kb.MoveFolder') return 'moved'
  if (e.command === 'kb.RenamePage' || e.command === 'kb.RenameFolder') return 'renamed'
  if (e.command === 'issues.AddComment') return 'commented on'
  if (e.command === 'issues.TrashComment') return 'trashed a comment on'
  if (e.command === 'issues.ClaimIssue') return 'claimed'
  if (e.command === 'issues.ReleaseIssue') return 'released'
  if (e.command === 'kb.SetChoicesDone' || e.command === 'issues.SetChoicesDone') return e.changes?.some((c) => c.field === 'choicesDone' && !c.to) ? 'reopened the choices on' : 'finished choosing on'
  // A custom attribute is named as written: "custom:Team" reads "Team".
  const words = e.changedFields.map((f) => (f.startsWith('custom:') ? f.slice(7) : (FIELD_WORDS[f] ?? f)))
  if (words.length === 0) return 'updated'
  return `updated the ${words.join(' and ')} of`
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
