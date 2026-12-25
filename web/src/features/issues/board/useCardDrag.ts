import { useEffect, useLayoutEffect, useRef, useState, type PointerEvent as ReactPointerEvent, type RefObject } from 'react'
import { raiseGhost } from './dragGhost'
import { createDragScroll } from './dragScroll'
import { dropPlaceAt, type DropPlace } from './dropPlace'

/** On a touch screen, a card held this long without moving lifts; then it drags, or opens its menu when let go. */
const HOLD_MS = 300
/** The pointer moves this far before a press becomes a drag. */
const DRAG_START_PX = 6

type Drag = { id: string; from: string; x: number; y: number; started: boolean; touch: boolean; held: boolean; el: HTMLElement; ghost?: HTMLElement }

/**
 * Drags cards with a mouse, pen or finger. `press` begins it on a card of the
 * column `from`. `onDrop` hears where the card was let go; `onHold` hears of a
 * card held on a touch screen and let go without moving. Escape cancels.
 */
export function useCardDrag({ enabled, columns, tabs, onDrop, onHold }: {
  enabled: boolean
  columns: RefObject<HTMLElement | null>
  tabs: RefObject<HTMLElement | null>
  onDrop: (issueId: string, from: string, to: string, index: number) => void
  onHold: (issueId: string, from: string) => void
}) {
  const [over, setOver] = useState<DropPlace | null>(null)
  const [dragging, setDragging] = useState<string | null>(null)
  const [lifted, setLifted] = useState<string | null>(null)
  const drag = useRef<Drag | null>(null)
  const suppressClick = useRef(false)
  const pressTimer = useRef<number | undefined>(undefined)
  // The window listeners are made once; they reach this render's callbacks through refs.
  const latest = useRef({ onDrop, onHold })
  useLayoutEffect(() => {
    latest.current = { onDrop, onHold }
  })
  const overRef = useRef<DropPlace | null>(null)
  const [handlers] = useState(() => {
    const updateDrop = (x: number, y: number) => {
      const d = drag.current
      if (!d) return
      const o = dropPlaceAt(x, y, d.id)
      if (o?.column === overRef.current?.column && o?.index === overRef.current?.index) return
      overRef.current = o
      setOver(o)
    }
    const scroll = createDragScroll()
    const end = (drop: boolean) => {
      const d = drag.current
      drag.current = null
      window.clearTimeout(pressTimer.current)
      scroll.stop()
      window.removeEventListener('pointermove', onMove)
      window.removeEventListener('pointerup', onUp)
      window.removeEventListener('pointercancel', onCancel)
      window.removeEventListener('keydown', onKey, true)
      window.removeEventListener('touchmove', onTouchMove)
      if (!d) return
      d.ghost?.remove()
      setLifted(null)
      if (d.touch && d.held && !d.started) {
        // A held card let go without moving: its menu. The touch's own end follows; cancelled, it
        // brings no mouse events or click to take focus out of the menu.
        const swallow = (e: TouchEvent) => e.preventDefault()
        window.addEventListener('touchend', swallow, { once: true, passive: false, capture: true })
        window.setTimeout(() => window.removeEventListener('touchend', swallow, { capture: true }), 400)
        suppressClick.current = true
        window.setTimeout(() => { suppressClick.current = false }, 400)
        if (drop) latest.current.onHold(d.id, d.from)
        return
      }
      const target = overRef.current
      overRef.current = null
      setOver(null)
      setDragging(null)
      if (d.started) {
        suppressClick.current = true
        window.setTimeout(() => { suppressClick.current = false }, 0)
        if (drop && target) latest.current.onDrop(d.id, d.from, target.column, target.index)
      }
    }
    function onMove(e: PointerEvent) {
      const d = drag.current
      if (!d) return
      const dx = e.clientX - d.x
      const dy = e.clientY - d.y
      if (!d.started) {
        if (Math.hypot(dx, dy) < DRAG_START_PX) return
        window.clearTimeout(pressTimer.current)
        // A touch that moves before the card lifts is a swipe or a scroll: the browser has it.
        if (d.touch && !d.held) {
          end(false)
          return
        }
        d.started = true
        d.ghost = raiseGhost(d.el)
        setDragging(d.id)
      }
      e.preventDefault()
      if (d.ghost) d.ghost.style.transform = `translate(${dx}px, ${dy}px) rotate(-2.2deg)`
      scroll.follow(e.clientX, e.clientY, tabs.current, columns.current, updateDrop)
      updateDrop(e.clientX, e.clientY)
    }
    function onUp() {
      end(true)
    }
    function onCancel() {
      end(false)
    }
    // Once a card is held, a finger's motion drags it rather than scrolling.
    function onTouchMove(e: TouchEvent) {
      if (drag.current?.held) e.preventDefault()
    }
    function onKey(e: KeyboardEvent) {
      if (e.key === 'Escape') {
        e.preventDefault()
        e.stopPropagation()
        end(false)
      }
    }
    const start = () => {
      window.addEventListener('pointermove', onMove)
      window.addEventListener('pointerup', onUp)
      window.addEventListener('pointercancel', onCancel)
      window.addEventListener('keydown', onKey, true)
      window.addEventListener('touchmove', onTouchMove, { passive: false })
    }
    return { start, end }
  })
  useEffect(() => () => handlers.end(false), [handlers])

  const press = (e: ReactPointerEvent<HTMLElement>, issueId: string, from: string) => {
    if (!enabled || drag.current || (e.pointerType === 'mouse' && e.button !== 0)) return
    if ((e.target as Element).closest('[data-testid="card-menu-button"], [data-testid="card-error"]')) return
    const el = e.currentTarget
    drag.current = { id: issueId, from, x: e.clientX, y: e.clientY, started: false, touch: e.pointerType === 'touch', held: false, el }
    handlers.start()
    if (e.pointerType === 'touch') {
      // Held still: the card lifts (EXPERIENCE Board card); let go, it opens the menu, moved, it drags.
      pressTimer.current = window.setTimeout(() => {
        const d = drag.current
        if (!d || d.started) return
        d.held = true
        setLifted(issueId)
      }, HOLD_MS)
    }
  }
  /** Whether a click is only the end of a drag or a hold, and so opens nothing. */
  const endsDrag = () => suppressClick.current
  return { over, dragging, lifted, press, endsDrag }
}
