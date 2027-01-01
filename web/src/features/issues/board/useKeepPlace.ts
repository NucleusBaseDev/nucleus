import { useLayoutEffect, type RefObject } from 'react'
import { contentBox } from '../../../ui/contentBox'

/** Longer than the time between two steps of the rail's animation (ui/AppFrame.module.css). */
const SETTLE_MS = 150

/**
 * Keeps the board's place while the content box changes its width, as when the
 * rail is hidden. In a wider box there is less to scroll, so the browser moves
 * the board back; when the room is gone again, the board returns to where the
 * user left it: sideways at any width, and up and down at the width it had.
 */
export function useKeepPlace({ columns, enabled }: { columns: RefObject<HTMLElement | null>; enabled: boolean }) {
  useLayoutEffect(() => {
    const board = columns.current
    const box = contentBox()
    if (!enabled || !board || !box || typeof ResizeObserver === 'undefined') return
    const here = () => ({ width: box.clientWidth, left: board.scrollLeft, top: box.scrollTop })
    let place = here()
    let width = place.width
    let settled = 0
    const onScroll = () => {
      // The browser's own corrections while the width changes aren't the user's place.
      if (box.clientWidth === width && performance.now() > settled) place = here()
    }
    const observer = new ResizeObserver(() => {
      if (box.clientWidth === width) return
      width = box.clientWidth
      settled = performance.now() + SETTLE_MS
      board.scrollLeft = place.left
      if (width === place.width) box.scrollTop = place.top
    })
    observer.observe(box)
    board.addEventListener('scroll', onScroll, { passive: true })
    box.addEventListener('scroll', onScroll, { passive: true })
    return () => {
      observer.disconnect()
      board.removeEventListener('scroll', onScroll)
      box.removeEventListener('scroll', onScroll)
    }
  }, [columns, enabled])
}
