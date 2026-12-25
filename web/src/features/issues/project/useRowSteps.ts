import { useLayoutEffect, useRef } from 'react'
import type { useIssueList } from '../../../data/issuesHooks'

// The cards and rows J/K and the arrows step through, and their groups.
const ITEMS = '[data-view-items] [data-testid="issue-row"], [data-view-items] [data-testid="board-card"]'
const OPENER = 'a[data-issue-opener]'
const GROUP = '[data-issue-group], [data-testid="board-column"]'

/**
 * ↑ ↓ and J K move focus between the issues, in the order shown; Enter opens
 * the one marked (it is a link). A step past what is loaded waits for the next
 * page (`loadMore`).
 */
export function useRowSteps({ model, hasMore, loadMore }: { model: ReturnType<typeof useIssueList>['model']; hasMore: boolean; loadMore: () => void }) {
  const pendingStep = useRef<{ origin: HTMLElement; delta: number } | null>(null)
  // False where there is nowhere to go, so the key stays the page's (an arrow still scrolls).
  const step = (delta: number) => {
    const rows = [...document.querySelectorAll(ITEMS)]
    const links = rows.map((r) => r.querySelector<HTMLElement>(OPENER))
    // From the row that holds focus, whatever in it does (a status button, Retry); with none, the first.
    const here = document.activeElement?.closest('[data-testid="issue-row"], [data-testid="board-card"]')
    const at = here ? rows.indexOf(here) : -1
    if (delta < 0 && at === 0) return false
    // A row not yet saved has no link: it is passed over.
    const ahead = at < 0 ? links : delta > 0 ? links.slice(at + 1) : links.slice(0, at).reverse()
    const next = ahead.find((link) => !!link)
    if (hasMore && here && (!next || next.closest(GROUP) !== here.closest(GROUP))) {
      pendingStep.current = { origin: here as HTMLElement, delta }
      loadMore()
      return
    }
    if (!next) return false
    next.focus()
  }
  // Continue a requested movement after enough pages have arrived to know the
  // next row in grouped order. Leave it pending across a failed load for Retry.
  useLayoutEffect(() => {
    const pending = pendingStep.current
    const origin = pending?.origin
    if (!origin || !origin.isConnected) { pendingStep.current = null; return }
    const active = document.activeElement
    if (active && active !== document.body && !origin.contains(active) && !(active as HTMLElement).matches('[data-retry-issues]')) {
      pendingStep.current = null
      return
    }
    const rows = [...document.querySelectorAll(ITEMS)]
    const at = rows.indexOf(origin)
    const candidates = pending.delta > 0 ? rows.slice(at + 1) : rows.slice(0, at).reverse()
    const next = candidates.map((r) => r.querySelector<HTMLElement>(OPENER)).find(Boolean)
    if (hasMore && (!next || next.closest(GROUP) !== origin.closest(GROUP))) {
      loadMore()
      return
    }
    pendingStep.current = null
    next?.focus()
  }, [model, hasMore, loadMore])

  // J and K move from anywhere; the arrows only from the page itself: elsewhere (the rail) they are not the list's.
  return (delta: number) => (e?: KeyboardEvent) => {
    const on = document.activeElement
    if (e?.key.startsWith('Arrow') && on && on !== document.body && !on.closest('#content')) return false
    return step(delta)
  }
}
