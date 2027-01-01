import { useLayoutEffect, useRef, useState, type KeyboardEvent, type RefObject } from 'react'

/** How far the board scrolls to show this column at its left edge. */
const startOf = (box: HTMLElement, i: number) =>
  (box.children[i] as HTMLElement).offsetLeft - box.offsetLeft - parseFloat(getComputedStyle(box).paddingLeft || '0')

/**
 * On a phone the board shows one column at a time. `active` is the one in
 * view; the tabs, their keys and swiping the columns change it. The board opens
 * at the column `first`, once it is known. `onChoose` hears of a column chosen
 * by its tab.
 */
export function useColumnTabs({ columns, count, first, phone, onChoose }: {
  columns: RefObject<HTMLElement | null>
  count: number
  first?: number
  phone: boolean
  onChoose?: (i: number) => void
}) {
  const [active, setActive] = useState(0)
  const opened = useRef(false)

  useLayoutEffect(() => {
    const box = columns.current
    if (!phone || !box || first === undefined || opened.current) return
    opened.current = true
    // Swiped already, it stays where it is. The scroll tells which tab is the current one.
    if (first > 0 && box.scrollLeft === 0) box.scrollTo({ left: startOf(box, first), behavior: 'instant' })
  }, [columns, first, phone])

  const scrollTo = (i: number) => {
    const box = columns.current
    if (box?.children[i]) box.scrollTo({ left: startOf(box, i), behavior: 'smooth' })
    setActive(i)
    onChoose?.(i)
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
