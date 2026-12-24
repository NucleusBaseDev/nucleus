import type { TodayItem, TodayPage } from './api.gen'
import { getJSON } from './client'

export type { TodayItem, TodayPage } from './api.gen'

export async function getToday(orgId: string, workspaceId: string, signal?: AbortSignal): Promise<TodayPage> {
  const all: TodayItem[] = []
  let cursor = ''
  let page: TodayPage
  do {
    const started = performance.now()
    const q = new URLSearchParams()
    if (workspaceId) q.set('workspaceId', workspaceId)
    if (cursor) q.set('cursor', cursor)
    page = await getJSON<TodayPage>(`/api/v1/o/${encodeURIComponent(orgId)}/today?${q}`, signal)
    page.rolloverInMs = Math.max(1, page.rolloverInMs - (performance.now() - started))
    all.push(...page.items)
    cursor = page.nextCursor ?? ''
  } while (cursor)
  return { ...page, items: all }
}
