import { useEffect, useRef } from 'react'
import { createPortal } from 'react-dom'
import './focusDot.css'

/** What takes the dot: controls and rows. Anything else that holds focus is a large area, and shows nothing. */
const CONTROLS = [
  'a[href]',
  'button',
  'input',
  'select',
  'textarea',
  'summary',
  'iframe',
  '.nucleus-prose',
  '.attr-chips',
  '.diff-formatted',
  ...['button', 'link', 'menuitem', 'menuitemradio', 'menuitemcheckbox', 'option', 'tab', 'radio', 'checkbox', 'switch', 'treeitem', 'textbox', 'combobox', 'slider'].map((role) => `[role="${role}"]`),
].join(', ')
/** A field drawn by a box around it: its dot hangs from the box. */
const BOXES = '.auth-input, .quick-add, .wizard-choice'
/** In these there is no room beside an item: the dot sits on its edge. */
const MENUS = '[role="menu"], [role="listbox"]'
// From a control's edge to the middle of its dot.
const GAP = 8
// A control taller than this is marked at its first line, or the first still showing, looked for this far apart.
const TALL = 64
const STEP = 24

/**
 * Whether the focused element is to be marked: a control that keyboard focus is
 * on, or that a click left focus on while the pointer-focus preference is on.
 */
function wanted(el: Element): boolean {
  if (!el.matches(CONTROLS)) return false
  // Marked by its screen (the issue just returned from): shown however it was reached.
  if (el.hasAttribute('data-focus-mark')) return true
  const { inputModality, pointerFocus, pointerFocused } = document.documentElement.dataset
  if (pointerFocused && pointerFocus === 'on') return true
  if (pointerFocused && inputModality === 'pointer') return false
  return el.matches(':focus-visible')
}

/** Where a control's dot goes, or null while the control is out of sight. */
function spot(el: Element): { x: number; y: number } | null {
  const box = (el.matches('input') ? el.closest(BOXES) : null) ?? (el.matches('a.issue-row-main') ? el.parentElement! : el)
  const r = box.getClientRects()[0]
  if (!r) return null
  // Scrolled out of sight, or under a bar or a dialog: the dot goes with its control.
  const shows = (at: number) => {
    const seen = document.elementFromPoint?.(r.left + Math.min(4, r.width / 2), at)
    return seen === undefined || (!!seen && box.contains(seen))
  }
  // Level with the middle of a control; with the first line of a tall one.
  let y = r.height > TALL ? r.top + 16 : r.top + r.height / 2
  if (r.height > TALL && !shows(y)) {
    const end = Math.min(r.bottom - 8, window.innerHeight)
    for (y = Math.max(y, STEP); y < end && !shows(y); y += STEP);
    if (y >= end) return null
  } else if (!shows(y)) return null
  if (el.closest(MENUS)) return { x: r.left, y }
  // Against the edge of the window: just inside.
  if (r.left < GAP + 6) return { x: r.left + GAP - 2, y }
  const x = r.left - GAP
  // Beside it where the dot has empty surface; where a neighbour stands in its way, under it.
  const crowded = [x, x - GAP / 2].some((at) => {
    const there = document.elementFromPoint?.(at, y)
    return !!there && !there.contains(box)
  })
  const under = r.bottom + GAP / 2
  // A tall control keeps it at the line showing: its foot may be far away, or off screen.
  return crowded && r.height <= TALL && under < window.innerHeight ? { x: r.left + r.width / 2, y: under } : { x, y }
}

/**
 * The focus indicator (DESIGN components.focus-indicator): one glowing dot
 * beside the focused control, never an outline. It follows the control while
 * the page scrolls or moves.
 */
export function FocusDot() {
  const dot = useRef<HTMLSpanElement>(null)
  useEffect(() => {
    let frame = 0
    const draw = () => {
      const el = document.activeElement
      const marked = el && wanted(el) ? el : null
      const at = marked && spot(marked)
      const node = dot.current!
      node.hidden = !at
      // Written only when it moves, so a still page stays still.
      const place = at && `translate(${at.x}px, ${at.y}px)`
      if (place && node.style.transform !== place) node.style.transform = place
      // Followed frame by frame only while there is a control to mark that is laid out at all.
      frame = marked?.getClientRects().length ? requestAnimationFrame(draw) : 0
    }
    const wake = () => {
      frame ||= requestAnimationFrame(draw)
    }
    const events = ['focusin', 'focusout', 'keydown', 'pointerdown'] as const
    for (const name of events) document.addEventListener(name, wake, true)
    wake()
    return () => {
      cancelAnimationFrame(frame)
      for (const name of events) document.removeEventListener(name, wake, true)
    }
  }, [])
  return createPortal(<span ref={dot} className="focus-dot" data-testid="focus-dot" aria-hidden="true" hidden />, document.body)
}
