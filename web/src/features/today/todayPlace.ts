import { useRouter } from '@tanstack/react-router'
import { useCallback, useEffect, useLayoutEffect, useState } from 'react'

/** How a Today was left: what was opened from it, the folded groups, and "All workspaces". */
type Left = { itemId?: string; folded: string[]; all: boolean }

/** By the entry in the browser's history and by the address, as contentBox keeps how far a screen was scrolled. */
const left = new Map<string, Left>()

/**
 * What going back to Today restores beside the scrolling. A new visit, also one
 * to the same address, starts without it.
 */
export function useTodayPlace() {
  const router = useRouter()
  const [{ entry, path, before }] = useState(() => {
    const { state, href, pathname } = router.latestLocation
    const key = state.__TSR_key ?? href
    return { entry: key, path: pathname, before: left.get(key) ?? (state.goesBack ? left.get(pathname) : undefined) }
  })
  const remember = useCallback((part: Partial<Left>) => {
    const now = { ...(left.get(entry) ?? { folded: [], all: false }), ...part }
    left.set(entry, now)
    left.set(path, now)
  }, [entry, path])
  // From here on it says how this visit is left.
  useEffect(() => remember({ folded: before?.folded ?? [], all: before?.all ?? false, itemId: undefined }), [remember, before])
  return { before, remember }
}

/** Puts the focus back on the row of the item that was opened from it, once it is drawn. */
export function useFocusOnReturn(itemId: string | undefined, ready: boolean) {
  useLayoutEffect(() => {
    if (!itemId || !ready) return
    const opener = document.querySelector<HTMLElement>(`[data-today-item="${CSS.escape(itemId)}"] [data-issue-opener]`)
    opener?.focus({ preventScroll: true })
  }, [itemId, ready])
}
