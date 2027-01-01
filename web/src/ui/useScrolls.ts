import { useLayoutEffect, useState, type RefObject } from 'react'

/** Whether a box holds more than it shows, so it scrolls. `content` is the one element in it. */
export function useScrolls(box: RefObject<HTMLElement | null>, content: RefObject<HTMLElement | null>) {
  const [scrolls, setScrolls] = useState(false)
  useLayoutEffect(() => {
    const el = box.current
    if (!el || !content.current || typeof ResizeObserver === 'undefined') return
    const watch = new ResizeObserver(() => setScrolls(el.scrollHeight > el.clientHeight + 1))
    watch.observe(el)
    watch.observe(content.current)
    return () => watch.disconnect()
  }, [box, content])
  return scrolls
}
