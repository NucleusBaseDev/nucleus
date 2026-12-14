/** The URL state of the Search screen. */
export type SearchParams = { q?: string; ws?: string[]; project?: string[]; kind?: 'page' | 'issue' }

declare module '@tanstack/react-router' {
  interface HistoryState {
    /** The workspace frame that opened organization-wide Search. */
    searchWorkspaceId?: string
  }
}

/** Reads the screen's URL search; unknown values are dropped. */
export function validateSearchParams(s: Record<string, unknown>): SearchParams {
  const list = (v: unknown) => (Array.isArray(v) ? v.filter((x): x is string => typeof x === 'string') : typeof v === 'string' ? [v] : [])
  const ws = list(s.ws)
  const project = list(s.project)
  return {
    ...(typeof s.q === 'string' && s.q ? { q: s.q } : {}),
    ...(ws.length ? { ws } : {}),
    ...(project.length ? { project } : {}),
    ...(s.kind === 'page' || s.kind === 'issue' ? { kind: s.kind } : {}),
  }
}
