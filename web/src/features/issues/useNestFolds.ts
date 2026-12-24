import { useCallback, useState } from 'react'
import { announce } from '../../ui/announce'
import { useCommands } from '../../ui/commands/registry'
import { readChoice, writeChoice } from './route'

/** More closed parents than this are not remembered: the oldest go first. */
const KEPT = 500

/**
 * The parents whose sub-issues are hidden in the list, by issue id: open
 * until closed, and remembered by this browser for each person and project, as
 * the group folds are. Binds → and ← to show and hide the sub-issues of the
 * row that holds focus.
 */
export function useNestFolds(userId: string, projectId: string) {
  const key = `nucleus.issues.closed-parents.${userId}.${projectId}`
  const [ids, setIds] = useState<string[]>(() => {
    try {
      const saved: unknown = JSON.parse(readChoice(key) ?? '[]')
      return Array.isArray(saved) ? saved.filter((x): x is string => typeof x === 'string') : []
    } catch {
      return []
    }
  })
  const closed = useCallback((id: string) => ids.includes(id), [ids])
  const setClosed = useCallback((which: string[], close: boolean) => {
    const rest = ids.filter((id) => !which.includes(id))
    const next = close ? [...rest, ...which].slice(-KEPT) : rest
    setIds(next)
    writeChoice(key, next.length ? JSON.stringify(next) : null)
  }, [ids, key])

  // False where there is nothing to show or hide, so the arrow stays the page's.
  const onKey = (close: boolean) => () => {
    const row = document.activeElement?.closest<HTMLElement>('[data-testid="issue-list"] [data-issue-id]')
    const toggle = row?.querySelector<HTMLElement>('[data-testid="sub-issues-toggle"]')
    if (!row || !toggle || (toggle.getAttribute('aria-expanded') === 'false') === close) return false
    setClosed([row.dataset.issueId!], close)
    announce(close ? 'Sub-issues hidden' : 'Sub-issues shown')
  }
  useCommands({ 'list.expand': onKey(false), 'list.collapse': onKey(true) })
  return { closed, setClosed }
}
