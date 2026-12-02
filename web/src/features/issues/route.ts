import { useRouterState } from '@tanstack/react-router'

/** The key prefix of the project the current route shows (its list or one of its issues), uppercase. */
export function prefixOfPath(path: string): string | undefined {
  const m = /\/o\/[^/]+\/(?:p\/([^/]+)|issue\/([^/]+?)-\d+)\/?$/i.exec(path)
  const raw = m?.[1] ?? m?.[2]
  return raw ? decodeURIComponent(raw).toUpperCase() : undefined
}

export function useCurrentPrefix() {
  return useRouterState({ select: (s) => prefixOfPath(s.location.pathname) })
}

// Scroll positions of project lists, restored on Back from an issue.
const scrolls = new Map<string, number>()

export function saveListScroll(key: string) {
  const box = document.getElementById('content')
  if (box) scrolls.set(key, box.scrollTop)
}

export function takeListScroll(key: string): number | undefined {
  const v = scrolls.get(key)
  scrolls.delete(key)
  return v
}

// The row to focus when returning to a list (EXPERIENCE Focus management: the originating row).
let returnTo: string | undefined

export function setReturnFocus(issueId: string) {
  returnTo = issueId
}

export function peekReturnFocus(): string | undefined {
  return returnTo
}

export function takeReturnFocus(): string | undefined {
  const v = returnTo
  returnTo = undefined
  return v
}
