import { useState, type KeyboardEvent, type RefObject } from 'react'

/**
 * On a phone the board shows one column at a time. `active` is the one in
 * view; the tabs, their keys and swiping the columns change it.
 */
export function useColumnTabs({ columns, count, phone }: { columns: RefObject<HTMLElement | null>; count: number; phone: boolean }) {
  const [active, setActive] = useState(0)

  const scrollTo = (i: number) => {
    const box = columns.current
    const col = box?.children[i] as HTMLElement | undefined
    if (box && col) box.scrollTo({ left: col.offsetLeft - box.offsetLeft - parseFloat(getComputedStyle(box).paddingLeft || '0'), behavior: 'smooth' })
    setActive(i)
  }

  /** Follows a swipe: the column nearest the start is the one in view. */
  const onScroll = () => {
    const box = columns.current
    if (!phone || !box || !box.children.length) return
    const first = box.children[0] as HTMLElement
    // Folded strips make the snap points uneven.
    const left = first.offsetLeft + box.scrollLeft
    let nearest = 0
    let distance = Infinity
    for (const [i, child] of [...box.children].entries()) {
      const gap = Math.abs((child as HTMLElement).offsetLeft - left)
      if (gap < distance) {
        nearest = i
        distance = gap
      }
    }
    setActive(nearest)
  }

  /** One tab stop; arrows, Home and End move between columns (WAI-ARIA tabs). */
  const onTabKey = (e: KeyboardEvent<HTMLElement>, i: number) => {
    const to = { ArrowLeft: i - 1, ArrowRight: i + 1, Home: 0, End: count - 1 }[e.key]
    if (to === undefined) return
    e.preventDefault()
    const next = (to + count) % count
    scrollTo(next)
    e.currentTarget.parentElement?.querySelectorAll<HTMLElement>('[role="tab"]')[next]?.focus()
  }

  return { active, scrollTo, onScroll, onTabKey }
}
