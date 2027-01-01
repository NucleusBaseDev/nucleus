import { useEffect, useState, type RefObject } from 'react'
import { contentBox } from './contentBox'

/**
 * Whether `target` has scrolled out at the top of the content box. Only the
 * component that asks is drawn again, and only when the answer changes.
 * `behindHeader`: it is out once the header that stays at the top covers it;
 * else once more than half of it has left the box.
 */
export function useScrolledAway(target: RefObject<HTMLElement | null>, { behindHeader }: { behindHeader: boolean }) {
  const [away, setAway] = useState(false)
  useEffect(() => {
    const box = contentBox()
    const el = target.current
    if (!box || !el || typeof IntersectionObserver === 'undefined') return
    let seen: IntersectionObserver | undefined
    const watch = (covered: number) => {
      seen?.disconnect()
      seen = new IntersectionObserver((entries) => {
        const e = entries[entries.length - 1]
        // Nothing of it is drawn, such as while a version is shown in its place.
        if (!e.boundingClientRect.height) return setAway(false)
        const inView = behindHeader ? e.isIntersecting : e.intersectionRatio >= 0.5
        setAway(!inView && e.boundingClientRect.top < (e.rootBounds?.top ?? 0))
      }, { root: box, rootMargin: `${-covered}px 0px 0px 0px`, threshold: behindHeader ? 0 : [0, 0.5] })
      seen.observe(el)
    }
    const header = behindHeader ? box.querySelector<HTMLElement>('[data-item-bar], [data-top-bar]') : null
    if (!header) {
      watch(0)
      return () => seen?.disconnect()
    }
    // The header is higher where its buttons take a line of their own.
    const sizes = new ResizeObserver(() => watch(header.offsetHeight))
    sizes.observe(header)
    return () => {
      sizes.disconnect()
      seen?.disconnect()
    }
  }, [target, behindHeader])
  return away
}
