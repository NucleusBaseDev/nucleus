import { useLayoutEffect, useRef, type RefObject } from 'react'

/** A little longer than a column takes to open or close (BoardColumn.module.css). */
const HOLD_MS = 320

type Hold = { until: number; changed: Set<string>; dropped: boolean; anchor: string | undefined; rest: number }

const columnOf = (el: Element | null | undefined) => el?.closest<HTMLElement>('[data-testid="board-column"]')

/**
 * Keeps the column under the pointer where it is while columns beside it open
 * to full width or close to a strip, by scrolling the board as they move.
 * During a drag the open columns also keep their width, so that there is room
 * to scroll. When the column with the focus opens or closes, the board keeps
 * it in view instead. `strips` is the columns that are strips now, `over` the
 * one a dragged card is held over.
 */
export function useSteadyColumns({ columns, strips, order, dragging, over, phone }: {
  columns: RefObject<HTMLElement | null>
  strips: string[]
  /** The columns shown, in order. */
  order: string
  dragging: boolean
  over: string | undefined
  phone: boolean
}) {
  /** Each column's place in the board and its width, at the last layout. */
  const places = useRef(new Map<string, { left: number; width: number }>())
  const hold = useRef<Hold | null>(null)
  const before = useRef(strips)
  const lastOver = useRef(over)
  const key = strips.join()

  useLayoutEffect(() => {
    if (over !== undefined) lastOver.current = over
  }, [over])

  useLayoutEffect(() => {
    const box = columns.current
    if (!box || typeof ResizeObserver === 'undefined') return
    // It runs after each layout and before the paint, so nothing is seen moving.
    const observer = new ResizeObserver(() => {
      const was = places.current
      const edge = box.getBoundingClientRect()
      const now = new Map<string, { left: number; width: number }>()
      for (const el of box.children as Iterable<HTMLElement>) {
        const r = el.getBoundingClientRect()
        now.set(el.dataset.drop ?? '', { left: r.left - edge.left + box.scrollLeft, width: r.width })
      }
      places.current = now
      const h = hold.current
      if (!h || performance.now() > h.until) return
      const focused = columnOf(document.activeElement)?.dataset.drop
      const shown = !h.dropped && focused !== undefined && h.changed.has(focused) ? now.get(focused) : undefined
      if (shown) {
        const past = shown.left + shown.width - box.scrollLeft - box.clientWidth
        if (past > 0) box.scrollLeft += past
        else if (shown.left < box.scrollLeft) box.scrollLeft = shown.left
        return
      }
      if (h.anchor === undefined) return
      const [from, to] = [was.get(h.anchor), now.get(h.anchor)]
      if (!from || !to) return
      // What the browser rounds, or can't scroll yet while the columns still grow, is made up for in the next step.
      const wanted = box.scrollLeft + to.left - from.left + h.rest
      box.scrollLeft = wanted
      h.rest = wanted - box.scrollLeft
    })
    for (const el of box.children) observer.observe(el)
    return () => observer.disconnect()
  }, [columns, order])

  // Before the next effect, which forgets what the strips were.
  useLayoutEffect(() => {
    const box = columns.current
    if (!box || !dragging) return
    const held = [...(box.children as Iterable<HTMLElement>)].filter((el) => !before.current.includes(el.dataset.drop ?? ''))
    for (const el of held) {
      const width = places.current.get(el.dataset.drop ?? '')?.width
      if (!width) continue
      const { paddingLeft, paddingRight } = getComputedStyle(el)
      el.style.flex = `0 0 ${width - parseFloat(paddingLeft) - parseFloat(paddingRight)}px`
      el.style.transition = 'none'
    }
    return () => {
      for (const el of held) {
        el.style.removeProperty('flex')
        el.style.removeProperty('transition')
      }
    }
  }, [columns, dragging])

  useLayoutEffect(() => {
    const box = columns.current
    const old = before.current
    const heldOver = lastOver.current
    before.current = strips
    if (!dragging) lastOver.current = undefined
    const changed = new Set([...old.filter((v) => !strips.includes(v)), ...strips.filter((v) => !old.includes(v))])
    if (!box || !changed.size) return
    // The phone's board snaps to a column by itself, but not during a drag. After a short one, what it held would work against that.
    if (phone && !dragging) {
      hold.current = null
      return
    }
    const hovered = columnOf(box.querySelector('[data-testid="board-column"]:hover'))?.dataset.drop
    hold.current = { until: performance.now() + HOLD_MS, changed, dropped: heldOver !== undefined, anchor: heldOver ?? hovered, rest: 0 }
    // `key` stands for `strips`.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [columns, key, dragging, phone])
}
