import { useEffect, useState, type RefObject } from 'react'

/**
 * Calls `onChange` when layout can move without an editor transaction: the
 * observed element resizes (a toggle opens, an image loads, the window
 * narrows, a soft keyboard opens) or anything scrolls (the page, a table's
 * own scroller).
 */
export function watchLayout(el: Element, onChange: () => void): () => void {
  let frame = 0
  const schedule = () => {
    cancelAnimationFrame(frame)
    frame = requestAnimationFrame(onChange)
  }
  const ro = new ResizeObserver(schedule)
  ro.observe(el)
  window.addEventListener('scroll', schedule, { capture: true, passive: true })
  window.addEventListener('resize', schedule)
  window.visualViewport?.addEventListener('resize', schedule)
  return () => {
    cancelAnimationFrame(frame)
    ro.disconnect()
    window.removeEventListener('scroll', schedule, { capture: true })
    window.removeEventListener('resize', schedule)
    window.visualViewport?.removeEventListener('resize', schedule)
  }
}

/** A counter that changes whenever watchLayout fires for the element; use it as an effect dependency to re-measure. */
export function useRelayout(ref: RefObject<Element | null>, active = true): number {
  const [tick, setTick] = useState(0)
  useEffect(() => {
    const el = ref.current
    if (!active || !el) return
    return watchLayout(el, () => setTick((t) => t + 1))
  }, [ref, active])
  return tick
}
