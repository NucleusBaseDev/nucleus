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
