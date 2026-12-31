import type { TodayItem, TodayPage } from './api.gen'
import { command, getJSON } from './client'

export type { TodayItem, TodayPage } from './api.gen'

/**
 * Tells the server that the user opened Today, for "Changed since you last
 * looked". Only the screen sends it, once per opening: a read or a refresh of
 * the list is no visit. A failure changes nothing the user can act on, so it
 * is dropped; the next opening records one again.
 */
export async function openToday(orgId: string, workspaceId: string): Promise<void> {
  await command('issues.OpenToday', { orgId, ...(workspaceId && { workspaceId }) }).catch(() => undefined)
}

/** Every due issue, page after page, with the first page of the other groups. */
export async function getToday(orgId: string, workspaceId: string, signal?: AbortSignal): Promise<TodayPage> {
  const all: TodayItem[] = []
  let cursor = ''
  let first: TodayPage | undefined
  let page: TodayPage
  do {
    const started = performance.now()
    const q = new URLSearchParams()
    if (workspaceId) q.set('workspaceId', workspaceId)
    if (cursor) q.set('cursor', cursor)
    page = await getJSON<TodayPage>(`/api/v1/o/${encodeURIComponent(orgId)}/today?${q}`, signal)
    page.rolloverInMs = Math.max(1, page.rolloverInMs - (performance.now() - started))
    first ??= page
    all.push(...page.items)
    cursor = page.nextCursor ?? ''
  } while (cursor)
  // A page after the first continues the due list alone.
  return { ...page, items: all, needsYou: first.needsYou, agentsAtWork: first.agentsAtWork, changed: first.changed }
}
