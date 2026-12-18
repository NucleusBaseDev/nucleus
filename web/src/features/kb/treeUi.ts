import { useSyncExternalStore } from 'react'

/**
 * Tree UI state per organization, outside React so it survives the phone
 * sheet closing and page switches: open folders, the row being renamed,
 * the roving focus, and the Knowledge and Projects sections' collapse. In memory only
 * (EXPERIENCE E18 leaves persistence open).
 */
export type TreeUi = {
  expanded: ReadonlySet<string>
  renaming: string | null
  focus: string | null
  collapsed: boolean
  /** The rail's Projects section (FEN-176), remembered like Knowledge's. */
  projectsCollapsed: boolean
}

type Store = { state: TreeUi; listeners: Set<() => void> }
const stores = new Map<string, Store>()

function store(orgId: string): Store {
  let s = stores.get(orgId)
  if (!s) {
    s = { state: { expanded: new Set(), renaming: null, focus: null, collapsed: false, projectsCollapsed: false }, listeners: new Set() }
    stores.set(orgId, s)
  }
  return s
}

export function updateTreeUi(orgId: string, fn: (s: TreeUi) => Partial<TreeUi>) {
  const s = store(orgId)
  s.state = { ...s.state, ...fn(s.state) }
  for (const l of s.listeners) l()
}

export function useTreeUi(orgId: string): TreeUi {
  const s = store(orgId)
  return useSyncExternalStore(
    (fn) => {
      s.listeners.add(fn)
      return () => {
        s.listeners.delete(fn)
      }
    },
    () => s.state,
  )
}

export function expand(orgId: string, ...ids: string[]) {
  updateTreeUi(orgId, (s) => {
    if (ids.every((id) => s.expanded.has(id))) return {}
    return { expanded: new Set([...s.expanded, ...ids]) }
  })
}

export function toggle(orgId: string, id: string) {
  updateTreeUi(orgId, (s) => {
    const next = new Set(s.expanded)
    if (next.has(id)) next.delete(id)
    else next.add(id)
    return { expanded: next }
  })
}

// A new page asks for its title to be focused once it opens.
let titleFocus: string | null = null
export function requestTitleFocus(pageId: string) {
  titleFocus = pageId
}
/** Whether pageId was just created and has not taken its title focus yet. */
export const peekTitleFocus = (pageId: string) => titleFocus === pageId
export function takeTitleFocus(pageId: string) {
  if (titleFocus !== pageId) return false
  titleFocus = null
  return true
}

/**
 * Whether a tree row's name is cut off: the one rule for showing the full
 * name of a folder or a page on hover and focus (FEN-45, FEN-164). A row
 * being renamed has no name to cut off.
 */
export function nameCutOff(row: HTMLElement | null): boolean {
  const name = row?.isConnected ? row.querySelector<HTMLElement>('.tree-name') : null
  return !!name && name.scrollWidth > name.clientWidth
}

/** "base", or "base 2", "base 3"… the first not used by a sibling (names are unique ignoring case). */
export function uniqueName(base: string, taken: string[]) {
  const used = new Set(taken.map((n) => n.toLowerCase()))
  if (!used.has(base.toLowerCase())) return base
  for (let i = 2; ; i++) if (!used.has(`${base} ${i}`.toLowerCase())) return `${base} ${i}`
}
