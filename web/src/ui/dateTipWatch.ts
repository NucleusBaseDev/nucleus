// When the full date of a DateText shows, and where (DateTip).

/** A pause before it shows, and before it goes. */
const SHOW_MS = 300
const HIDE_MS = 150
/** A finger that stays this long holds the date, and one that moves this far scrolls. */
const HOLD_MS = 300
const MOVE_PX = 6

const GAP = 6
const EDGE = 8

const DATE = 'time[data-full-date]'
/** What takes presses of its own: a long press there is its menu, its drag or the browser's. */
const PRESSED = 'a[href], button, [data-movable]'

export type Tip = { date: HTMLElement; by: 'pointer' | 'focus' | 'hold' }

const dateAt = (target: EventTarget | null) => (target instanceof Element ? target.closest<HTMLElement>(DATE) : null)

/** The date to show with the focus: the focused one, the one in a focused link or button, or that of the row whose main control has it. */
function dateOfFocus(target: EventTarget | null): HTMLElement | null {
  if (!(target instanceof HTMLElement) || !target.matches(':focus-visible')) return null
  if (target.matches(DATE)) return target
  if (!target.matches('a[href], button')) return null
  return (target.hasAttribute('data-date-of-row') ? target.closest('li, [data-date-row]') : target)?.querySelector<HTMLElement>(DATE) ?? null
}

const drawn = (date: HTMLElement) => {
  const at = date.getBoundingClientRect()
  return date.isConnected && at.width > 0 && at.bottom > 0 && at.top < window.innerHeight
}

/** Calls `show` with the date whose full form is to be shown, or null. Returns what stops it. */
export function watchDates(show: (tip: Tip | null) => void, box: () => HTMLElement | null): () => void {
  const stop = new AbortController()
  let tip: Tip | null = null
  let coming: Tip | null = null
  let going = false
  let timer: ReturnType<typeof setTimeout> | undefined
  let press = { x: 0, y: 0 }
  // The date can go while it is shown, such as with its screen.
  const removed = new MutationObserver(() => {
    if (tip && !tip.date.isConnected) set(null)
  })

  const rest = () => {
    clearTimeout(timer)
    coming = null
    going = false
  }
  const set = (next: Tip | null) => {
    rest()
    if (!next && !tip) return
    tip = next && drawn(next.date) ? next : null
    removed.disconnect()
    if (tip) removed.observe(document.body, { childList: true, subtree: true })
    show(tip)
  }
  const soon = (next: Tip, ms: number) => {
    rest()
    coming = next
    timer = setTimeout(() => set(next), ms)
  }
  const leave = () => {
    if (coming?.by === 'pointer') rest()
    if (tip?.by !== 'pointer' || going) return
    rest()
    going = true
    timer = setTimeout(() => set(null), HIDE_MS)
  }
  /** Whether the pointer is on the date, on its tip, or on the way between them. */
  const near = (e: PointerEvent) => {
    const rects = [tip?.date, box()].flatMap((el) => (el ? [el.getBoundingClientRect()] : []))
    return rects.length > 0
      && e.clientX >= Math.min(...rects.map((r) => r.left)) && e.clientX <= Math.max(...rects.map((r) => r.right))
      && e.clientY >= Math.min(...rects.map((r) => r.top)) && e.clientY <= Math.max(...rects.map((r) => r.bottom))
  }
  const on = <K extends keyof DocumentEventMap>(type: K, listener: (e: DocumentEventMap[K]) => void) =>
    document.addEventListener(type, listener, { capture: true, signal: stop.signal })

  on('pointerover', (e) => {
    if (e.pointerType === 'touch') return
    const date = dateAt(e.target)
    if (!date) {
      if (coming?.by === 'pointer') rest()
    } else if (date !== tip?.date && date !== coming?.date) soon({ date, by: 'pointer' }, SHOW_MS)
  })
  on('pointermove', (e) => {
    if (e.pointerType === 'touch') {
      if (coming?.by === 'hold' && Math.hypot(e.clientX - press.x, e.clientY - press.y) >= MOVE_PX) rest()
    } else if (tip?.by === 'pointer') {
      if (near(e)) {
        if (going) rest()
      } else if (!coming || dateAt(e.target) !== coming.date) leave() // The next date's tip replaces this one.
    }
  })
  on('pointerout', (e) => {
    // Out of the window.
    if (!e.relatedTarget && e.pointerType !== 'touch') leave()
  })
  on('pointerdown', (e) => {
    set(null)
    const date = e.pointerType === 'touch' ? dateAt(e.target) : null
    if (!date || date.closest(PRESSED)) return
    press = { x: e.clientX, y: e.clientY }
    soon({ date, by: 'hold' }, HOLD_MS)
  })
  const letGo = () => {
    if (coming?.by === 'hold') rest()
  }
  on('pointerup', letGo)
  on('pointercancel', letGo)
  on('contextmenu', (e) => {
    if ((coming ?? tip)?.by === 'hold') e.preventDefault()
  })
  on('focusin', (e) => {
    const date = dateOfFocus(e.target)
    if (date) soon({ date, by: 'focus' }, SHOW_MS)
  })
  on('focusout', () => {
    if (coming?.by === 'focus') rest()
    if (tip?.by === 'focus') set(null)
  })
  on('keydown', (e) => {
    if (e.key !== 'Escape' || e.isComposing || !tip) return
    // With the focus on its date, Escape closes the tip and no more; a pointer resting on one must not take it from what has the focus.
    if (tip.by === 'focus') {
      e.preventDefault()
      e.stopPropagation()
    }
    set(null)
  })
  const moved = () => {
    // Focusing a date out of view scrolls it into view: the tip follows it.
    if (tip?.by === 'focus') set({ ...tip })
    else if (tip || coming?.by !== 'focus') set(null)
  }
  on('scroll', moved)
  window.addEventListener('resize', moved, { signal: stop.signal })

  return () => {
    stop.abort()
    removed.disconnect()
    rest()
  }
}

/**
 * Puts the tip over the date, or under it where that is nearer: clear of the
 * link or button the date is in, which is what the person is about to press.
 */
export function placeTip(box: HTMLElement, date: HTMLElement) {
  const at = date.getBoundingClientRect()
  const control = date.closest('a[href], button')?.getBoundingClientRect() ?? at
  const { width, height } = box.getBoundingClientRect()
  const over = control.top - GAP - height
  const under = control.bottom + GAP
  const fits = under + height <= window.innerHeight - EDGE
  const top = over < EDGE || (fits && control.bottom - at.bottom < at.top - control.top - EDGE) ? under : over
  box.style.left = `${Math.max(EDGE, Math.min(at.left + (at.width - width) / 2, window.innerWidth - EDGE - width))}px`
  box.style.top = `${Math.max(EDGE, Math.min(top, window.innerHeight - EDGE - height))}px`
}
