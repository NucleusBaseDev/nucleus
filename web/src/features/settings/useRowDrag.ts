import { useEffect, useLayoutEffect, useRef, useState, type PointerEvent as ReactPointerEvent, type RefObject } from 'react'
import { contentBox } from '../../ui/contentBox'

/** The pointer moves this far before a press is a drag. */
const START_PX = 4
/** This close to the top or bottom of the screen, it scrolls by this much at a time. */
const EDGE_PX = 48
const STEP_PX = 8

/** A row under way: the place it would get among the others, and how far it is from its own. */
export type RowDrag = { key: string; index: number; dy: number }

/** The place of a row let go at y among the other rows: inside its own group. */
function placeAt(list: HTMLElement, key: string, y: number): number {
  const rows = [...list.querySelectorAll<HTMLElement>('[data-row-key]')]
  const me = rows.findIndex((r) => r.dataset.rowKey === key)
  const others = rows.filter((_, i) => i !== me)
  const group = others.filter((r) => r.dataset.group === rows[me]?.dataset.group)
  if (!group.length) return me
  const above = group.filter((r) => {
    const box = r.getBoundingClientRect()
    return y > box.top + box.height / 2
  })
  return others.indexOf(group[0]) + above.length
}

/**
 * Drags a list's rows by their handles, with a mouse, a pen or a finger.
 * `press` begins it; `onDrop` hears the place among the other rows. Escape
 * cancels. A handle needs `touch-action: none`, or the browser scrolls.
 */
export function useRowDrag(list: RefObject<HTMLElement | null>, onDrop: (key: string, index: number) => void) {
  const [drag, setDrag] = useState<RowDrag | null>(null)
  // The window listeners are made once; they reach this render's callback through a ref.
  const latest = useRef(onDrop)
  useLayoutEffect(() => {
    latest.current = onDrop
  })
  const [handlers] = useState(() => {
    let held: { key: string; from: number; y: number; scrolled: number; index: number; started: boolean } | null = null
    let frame = 0
    const scrollTop = () => contentBox()?.scrollTop ?? 0

    const follow = () => {
      if (!held || !list.current) return
      held.index = placeAt(list.current, held.key, held.y)
      setDrag({ key: held.key, index: held.index, dy: held.y - held.from + scrollTop() - held.scrolled })
    }
    // Keeps on while the pointer rests near an edge.
    const scroll = () => {
      const box = contentBox()
      if (!box || !held) return
      const { top, bottom } = box.getBoundingClientRect()
      const step = held.y < top + EDGE_PX ? -STEP_PX : held.y > bottom - EDGE_PX ? STEP_PX : 0
      const before = box.scrollTop
      if (step) box.scrollTop += step
      if (box.scrollTop === before) return
      follow()
      frame = requestAnimationFrame(scroll)
    }
    const end = (drop: boolean) => {
      const was = held
      held = null
      cancelAnimationFrame(frame)
      window.removeEventListener('pointermove', onMove)
      window.removeEventListener('pointerup', onUp)
      window.removeEventListener('pointercancel', onCancel)
      window.removeEventListener('keydown', onKey, true)
      if (!was) return
      setDrag(null)
      if (drop && was.started) latest.current(was.key, was.index)
    }
    function onMove(e: PointerEvent) {
      if (!held) return
      held.y = e.clientY
      if (!held.started && Math.abs(held.y - held.from) < START_PX) return
      held.started = true
      e.preventDefault()
      follow()
      cancelAnimationFrame(frame)
      frame = requestAnimationFrame(scroll)
    }
    function onUp() {
      end(true)
    }
    function onCancel() {
      end(false)
    }
    function onKey(e: KeyboardEvent) {
      if (e.key !== 'Escape') return
      e.preventDefault()
      e.stopPropagation()
      end(false)
    }
    const start = (key: string, y: number) => {
      if (held) return
      held = { key, from: y, y, scrolled: scrollTop(), index: 0, started: false }
      window.addEventListener('pointermove', onMove)
      window.addEventListener('pointerup', onUp)
      window.addEventListener('pointercancel', onCancel)
      window.addEventListener('keydown', onKey, true)
    }
    return { start, end }
  })
  useEffect(() => () => handlers.end(false), [handlers])

  const press = (e: ReactPointerEvent, key: string) => {
    if (e.isPrimary && e.button === 0) handlers.start(key, e.clientY)
  }
  return { drag, press }
}
