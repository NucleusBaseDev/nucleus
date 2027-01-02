import { useSyncExternalStore } from 'react'

/** More than a browser's own bars take when they come and go. */
const KEYBOARD_MIN_PX = 150

/**
 * What the on-screen keyboard leaves of the page, as "height top below", or '' while
 * there is none. The keyboard makes only the visual viewport smaller, so what
 * is at the foot of the page is under it. Zooming in does that too: its scale
 * is counted out.
 */
function keyboardView() {
  const view = window.visualViewport
  if (!view || document.documentElement.clientHeight - view.height * view.scale < KEYBOARD_MIN_PX) return ''
  return [view.height, view.offsetTop, Math.max(0, document.documentElement.clientHeight - view.height - view.offsetTop)].map(Math.round).join(' ')
}

function onChange(changed: () => void) {
  const view = window.visualViewport
  view?.addEventListener('resize', changed)
  view?.addEventListener('scroll', changed)
  return () => {
    view?.removeEventListener('resize', changed)
    view?.removeEventListener('scroll', changed)
  }
}

/** The part of the page in sight while the on-screen keyboard is open, and how much of it is `below` that; undefined while it is closed. */
export function useKeyboardView(): { height: number; top: number; below: number } | undefined {
  const at = useSyncExternalStore(onChange, keyboardView)
  if (!at) return undefined
  const [height, top, below] = at.split(' ').map(Number)
  return { height, top, below }
}
