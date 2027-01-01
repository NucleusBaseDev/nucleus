import { useLayoutEffect, useState } from 'react'

/** From this width of the screen's own room the right column stands beside the text; the same width is in ItemLayout.module.css. */
const ROOM_FOR_TWO = 800

/** Whether an item's screen has room for the right column beside its text. Where it hasn't, the column is below the text. */
export function useSideBeside(screen: HTMLElement | null) {
  const [beside, setBeside] = useState(false)
  useLayoutEffect(() => {
    if (!screen || typeof ResizeObserver === 'undefined') return
    const watch = new ResizeObserver(([entry]) => setBeside(entry.contentRect.width >= ROOM_FOR_TWO))
    watch.observe(screen)
    return () => watch.disconnect()
  }, [screen])
  return beside
}
