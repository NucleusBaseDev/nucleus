import type { TodayChanges, TodayIssues, TodayItem, TodayPage } from './api.gen'
import { command, getJSON } from './client'

export type { TodayChange, TodayItem, TodayPage } from './api.gen'

/** A group that the server gives a page at a time. The due list is read whole. */
export type PagedGroup = 'needsYou' | 'agentsAtWork' | 'changed'
const PAGED: PagedGroup[] = ['needsYou', 'agentsAtWork', 'changed']

/** Today as this tab has read it: every due issue, and as many pages of each other group as were asked for. */
export type TodayRead = TodayPage & {
  /** Pages asked for, where that is more than one. Reading again brings as many. */
  pages?: Partial<Record<PagedGroup, number>>
  /** When the read started (IssueChanges.mark): this tab's later changes may be missing from it. */
  countedAt?: number
}

/** Marks the read of Today's own screen (useQuery's meta), so that a change to a page has it read again only while Today is open. */
export const TODAY_SCREEN = 'todayScreen'

export const todayKey = (orgId: string, workspaceId: string) => ['today', orgId, workspaceId] as const

/**
 * Tells the server that the user opened Today, for "Changed since you last
 * looked". Only the screen sends it, once per opening: a read or a refresh of
 * the list is no visit. A failure changes nothing the user can act on, so it
 * is dropped; the next opening records one again.
 */
export async function openToday(orgId: string, workspaceId: string): Promise<void> {
  await command('issues.OpenToday', { orgId, ...(workspaceId && { workspaceId }) }).catch(() => undefined)
}

async function readPage(orgId: string, workspaceId: string, cursor: string | undefined, signal?: AbortSignal): Promise<TodayPage> {
  const started = performance.now()
  const q = new URLSearchParams()
  if (workspaceId) q.set('workspaceId', workspaceId)
  if (cursor) q.set('cursor', cursor)
  const page = await getJSON<TodayPage>(`/api/v1/o/${encodeURIComponent(orgId)}/today?${q}`, signal)
  page.rolloverInMs = Math.max(1, page.rolloverInMs - (performance.now() - started))
  return page
}

/** Every due issue, page after page, with the other groups up to the pages that `wanted` asks for by then. */
export async function getToday(orgId: string, workspaceId: string, signal?: AbortSignal, wanted: () => TodayRead['pages'] = () => undefined): Promise<TodayRead> {
  const items: TodayItem[] = []
  let first: TodayPage | undefined
  let page: TodayPage
  do {
    page = await readPage(orgId, workspaceId, first && page!.nextCursor, signal)
    first ??= page
    items.push(...page.items)
  } while (page.nextCursor)
  // A page after the first continues the due list alone.
  let read: TodayRead = { ...page, items, needsYou: first.needsYou, agentsAtWork: first.agentsAtWork, changed: first.changed }
  for (const group of PAGED) {
    for (let n = 1; n < (wanted()?.[group] ?? 1) && read[group]?.nextCursor; n++) {
      read = withMore(read, group, await readPage(orgId, workspaceId, read[group].nextCursor, signal))
    }
  }
  return { ...read, pages: wanted() }
}

/** One more page of a group. */
export const getMoreToday = (orgId: string, workspaceId: string, cursor: string) => readPage(orgId, workspaceId, cursor)

/** The read with the next page of a group at its end. An item that moved between the two reads stays where it was first. */
export function withMore(read: TodayRead, group: PagedGroup, next: TodayPage): TodayRead {
  const add = <T, G extends { items: T[] }>(have: G | null, more: G | null, id: (item: T) => string): G | null => {
    if (!have || !more) return have
    const seen = new Set(have.items.map(id))
    return { ...more, items: [...have.items, ...more.items.filter((item) => !seen.has(id(item)))] }
  }
  if (group === 'changed') return { ...read, changed: add<TodayChanges['items'][number], TodayChanges>(read.changed, next.changed, (c) => c.itemId) }
  return { ...read, [group]: add<TodayItem, TodayIssues>(read[group], next[group], (i) => i.issue.id) }
}

/** Every issue the read names, in whichever group. */
export const issuesOf = (read: TodayPage): TodayItem[] => [
  ...read.items,
  ...(read.needsYou?.items ?? []),
  ...(read.agentsAtWork?.items ?? []),
  ...(read.changed?.items ?? []).flatMap((c) => (c.issue ? [c.issue] : [])),
]
