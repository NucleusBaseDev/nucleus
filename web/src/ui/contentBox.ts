import { useLayoutEffect, useRef, useState } from 'react'
import { useRouter, useRouterState } from '@tanstack/react-router'

/**
 * The content box: the one element that scrolls a screen, on every width. The
 * text of an issue or page scrolls in it; the right column beside it is a
 * scroller of its own that stays in place (ui/ItemLayout.tsx).
 */
export const contentBox = () => document.getElementById('content')

/** Goes back to the top of the screen, smoothly unless motion is reduced. */
export function scrollToTop() {
  contentBox()?.scrollTo?.({ top: 0, behavior: window.matchMedia?.('(prefers-reduced-motion: reduce)').matches ? 'instant' : 'smooth' })
}

declare module '@tanstack/react-router' {
  interface HistoryState {
    /** This navigation goes back to an item, by Back or Esc: its text is where it was left. */
    goesBack?: true
  }
}

/** Where each item was left, by its entry in the browser's history and by its address. */
const places = new Map<string, number>()

/**
 * Opens an item at the top of its text, and brings its text back to where it
 * was when the browser's Back or Forward, or the app's own Back, returns to it.
 * `ready`: the item is drawn. Answers whether it returned, so that a link to a
 * heading doesn't move it again.
 */
export function useReturnToPlace(ready: boolean): boolean {
  const router = useRouter()
  // The screen stays for a moment after the address has changed: it follows its own only.
  const [path] = useState(() => router.latestLocation.pathname)
  const location = useRouterState({ select: (s) => s.location })
  const mine = location.pathname === path
  const entry = location.state.__TSR_key ?? location.href
  const saved = !mine ? undefined : places.get(entry) ?? (location.state.goesBack ? places.get(path) : undefined)
  const opened = useRef(false)
  const shown = useRef<{ entry: string; target?: number } | null>(null)

  useLayoutEffect(() => {
    const box = contentBox()
    if (!ready || !mine || !box) return
    const first = !opened.current
    opened.current = true
    const now: { entry: string; target?: number } = { entry, target: saved }
    shown.current = now
    if (saved === undefined) {
      if (first) box.scrollTop = 0
      return
    }
    return holdPlace(box, saved, () => { now.target = undefined })
    // Only another entry moves the text; `saved` belongs to it.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [ready, mine, entry])

  useLayoutEffect(() => router.subscribe('onBeforeNavigate', () => {
    const box = contentBox()
    const at = shown.current
    if (!box || !at) return
    const top = at.target ?? box.scrollTop
    places.set(at.entry, top)
    places.set(path, top)
  }), [router, path])

  return saved !== undefined
}

/** Keeps the box at this place while the item's images and lists still arrive: until the user does something, or three seconds. */
function holdPlace(box: HTMLElement, top: number, onDone: () => void) {
  const inputs = ['wheel', 'touchstart', 'pointerdown', 'keydown'] as const
  const apply = () => { box.scrollTop = top }
  apply()
  const sizes = typeof ResizeObserver === 'undefined' ? undefined : new ResizeObserver(apply)
  for (const child of box.children) sizes?.observe(child)
  const stop = () => {
    sizes?.disconnect()
    clearTimeout(timer)
    for (const type of inputs) window.removeEventListener(type, stop, true)
    onDone()
  }
  const timer = setTimeout(stop, 3000)
  for (const type of inputs) window.addEventListener(type, stop, { capture: true, passive: true })
  return stop
}
