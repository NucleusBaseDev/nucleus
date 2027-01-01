// The pages and issues opened last in this browser, per organization, so the
// editor can suggest them first. Only ids are kept: names come from the title
// index, so an item the user can no longer see is never shown.

import { useEffect } from 'react'

export type RecentKind = 'page' | 'issue'

const PREFIX = 'nucleus.recent.'
const MAX = 10
const keyOf = (orgId: string, kind: RecentKind) => `${PREFIX}${orgId}.${kind}`

/** The ids opened last, latest first; none when the browser refuses its storage. */
export function readRecent(orgId: string, kind: RecentKind): string[] {
  try {
    const ids: unknown = JSON.parse(localStorage.getItem(keyOf(orgId, kind)) ?? '[]')
    return Array.isArray(ids) ? ids.filter((id): id is string => typeof id === 'string').slice(0, MAX) : []
  } catch {
    return []
  }
}

/** Puts an opened item first. */
export function recordOpened(orgId: string, kind: RecentKind, id: string) {
  const ids = [id, ...readRecent(orgId, kind).filter((other) => other !== id)].slice(0, MAX)
  try {
    localStorage.setItem(keyOf(orgId, kind), JSON.stringify(ids))
  } catch {
    // Not remembered.
  }
}

/** Forgets every organization's opened items: the next user of this browser starts without them. */
export function clearRecent() {
  try {
    for (const key of Object.keys(localStorage)) if (key.startsWith(PREFIX)) localStorage.removeItem(key)
  } catch {
    // Nothing was remembered.
  }
}

/** Remembers the item a screen shows; undefined until it has loaded. */
export function useRecordOpened(orgId: string, kind: RecentKind, id: string | undefined) {
  useEffect(() => {
    if (id) recordOpened(orgId, kind, id)
  }, [orgId, kind, id])
}

/**
 * Items matching the query: one whose key or name (`nameOf`) is typed in full
 * (also when the filter's limit leaves it out), then the recently opened ones,
 * latest first, then the others in the filter's order.
 */
export function recentFirst<T extends { id: string }>(items: T[], recent: string[], query: string, filter: (items: T[], query: string) => T[], nameOf: (item: T) => string): T[] {
  const ids = new Set(recent)
  const opened = filter(items.filter((i) => ids.has(i.id)), query).sort((a, b) => recent.indexOf(a.id) - recent.indexOf(b.id))
  const found = [...opened, ...filter(items, query).filter((i) => !ids.has(i.id))]
  const typed = query.trim().toLowerCase()
  const exact = typed ? items.filter((i) => nameOf(i).toLowerCase() === typed) : []
  return exact.length ? [...exact, ...found.filter((i) => !exact.includes(i))] : found
}
