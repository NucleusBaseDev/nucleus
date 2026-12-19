import { useRouterState } from '@tanstack/react-router'
import { useCallback, useEffect, useState } from 'react'
import { validateViewSearch, type ListGroup, type GroupField, type ViewSearch } from '../../data/issueView'

/** The key prefix of the project the current route shows (its list or one of its issues), uppercase. */
export function prefixOfPath(path: string): string | undefined {
  const m = /\/o\/[^/]+\/(?:p\/([^/]+)|issue\/([^/]+?)-\d+)\/?$/i.exec(path)
  const raw = m?.[1] ?? m?.[2]
  return raw ? decodeURIComponent(raw).toUpperCase() : undefined
}

export function useCurrentPrefix() {
  return useRouterState({ select: (s) => prefixOfPath(s.location.pathname) })
}

// Scroll positions of project lists and boards, restored on Back from an issue.
const scrolls = new Map<string, { top: number; left: number }>()

export function saveListScroll(key: string) {
  const box = document.getElementById('content')
  const board = document.querySelector<HTMLElement>('[data-testid="board"] .board-columns')
  if (box) scrolls.set(key, { top: box.scrollTop, left: board?.scrollLeft ?? 0 })
}

export function takeListScroll(key: string): { top: number; left: number } | undefined {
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

// "New issue" from the palette: the project list's quick-add takes focus once it shows.
let quickAddWanted: string | undefined
const quickAddListeners = new Set<() => void>()

/** Asks the project's list to focus its quick add, now if it shows, else once it does. */
export function requestQuickAdd(projectId: string) {
  quickAddWanted = projectId
  for (const l of quickAddListeners) l()
}

/** Focuses the project's quick-add field (`focus` answers whether it could) when New issue asks for it. */
export function useQuickAddRequest(projectId: string, focus: () => boolean, ready: boolean) {
  const [asked, setAsked] = useState(0)
  useEffect(() => {
    const l = () => setAsked((n) => n + 1)
    quickAddListeners.add(l)
    return () => {
      quickAddListeners.delete(l)
    }
  }, [])
  useEffect(() => {
    if (quickAddWanted === projectId && ready && focus()) quickAddWanted = undefined
    // focus is remade each render; a request or readiness decides.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [asked, ready, projectId])
}

// ---- the list view, per project (FR-40, FR-46, FR-47) -------------------------

/** List or board, remembered per project in this browser. */
export type ListMode = 'list' | 'board'

const modeKey = (orgId: string, projectId: string) => `nucleus.issues.mode.${orgId}.${projectId}`
const viewMemoryKey = (orgId: string, projectId: string) => `nucleus.issues.view.${orgId}.${projectId}`

function read(key: string): string | null {
  try {
    return window.localStorage.getItem(key)
  } catch {
    return null
  }
}

function write(key: string, value: string | null) {
  try {
    if (value === null) window.localStorage.removeItem(key)
    else window.localStorage.setItem(key, value)
  } catch {
    // Not remembered.
  }
}

/** The project screen is keyed by user and project. Keep list and board choices
 * separate, including the empty group value used by both labels and assignees. */
export function useGroupFolds(userId: string, projectId: string, mode: ListMode, field: GroupField) {
  const key = `nucleus.issues.folds.${userId}.${projectId}`
  const [choices, setChoices] = useState<Record<string, boolean>>(() => {
    try {
      const saved = JSON.parse(read(key) ?? '{}')
      return saved && typeof saved === 'object' ? saved : {}
    } catch {
      return {}
    }
  })
  const id = useCallback((value: string) => `${mode}.${field}.${value}`, [mode, field])
  const folded = useCallback((group: ListGroup) => {
    const choice = choices[id(group.value)]
    return typeof choice === 'boolean' ? choice : mode === 'list' && group.status?.category === 'done'
  }, [choices, id, mode])
  const setFolded = useCallback((groups: ListGroup[], fold: boolean) => {
    const next = { ...choices }
    for (const group of groups) next[id(group.value)] = fold
    setChoices(next)
    write(key, JSON.stringify(next))
  }, [choices, id, key])
  return { folded, setFolded }
}

const lastProjectKey = (orgId: string, workspaceId: string) => `nucleus.issues.last-project.${orgId}.${workspaceId}`
export const lastProject = (orgId: string, workspaceId: string) => read(lastProjectKey(orgId, workspaceId))
export const rememberProject = (orgId: string, workspaceId: string, projectId: string) => write(lastProjectKey(orgId, workspaceId), projectId)

export function listMode(orgId: string, projectId: string): ListMode {
  return read(modeKey(orgId, projectId)) === 'board' ? 'board' : 'list'
}

export function rememberListMode(orgId: string, projectId: string, mode: ListMode) {
  write(modeKey(orgId, projectId), mode)
}

/** The filters, sort and grouping last used on the project, as search params (none: the default view). */
export function rememberedView(orgId: string, projectId: string): ViewSearch {
  const raw = read(viewMemoryKey(orgId, projectId))
  if (!raw) return {}
  try {
    return validateViewSearch(JSON.parse(raw) as Record<string, unknown>)
  } catch {
    return {}
  }
}

export function rememberView(orgId: string, projectId: string, search: ViewSearch) {
  write(viewMemoryKey(orgId, projectId), Object.keys(search).length ? JSON.stringify(search) : null)
}

declare module '@tanstack/react-router' {
  interface HistoryState {
    /** The list or board view an issue was opened from: Back returns to it and J/K step through it (FEN-68). */
    listView?: ViewSearch
  }
}
