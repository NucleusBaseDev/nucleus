import { useEffect, useLayoutEffect, useRef, type RefObject } from 'react'
import { contentBox } from './contentBox'
import { fieldOf } from './shortcuts'

const FOCUSABLE = 'a[href], button, input, textarea, select, [tabindex], [contenteditable="true"]'

/** What Tab reaches in an element, in its order. */
function tabStops(root: HTMLElement) {
  return [...root.querySelectorAll<HTMLElement>(FOCUSABLE)].filter((el) => el.tabIndex >= 0 && !el.matches(':disabled') && !el.closest('[inert]') && el.getClientRects().length > 0)
}

/**
 * Makes everything around the panel in its frame inert, also what comes while it
 * is open, such as a comment box that had to load. The message stays: its Undo is
 * for what was just done in the panel. Answers how to undo it.
 */
function holdAround(panel: HTMLElement, frame: HTMLElement) {
  const held: HTMLElement[] = []
  const hold = (el: HTMLElement, parent: HTMLElement) => {
    for (const other of parent.children) {
      if (other === el || !(other instanceof HTMLElement) || other.hasAttribute('inert') || other.hasAttribute('data-message-place')) continue
      other.setAttribute('inert', '')
      held.push(other)
    }
  }
  const around: [HTMLElement, HTMLElement][] = []
  for (let el = panel; el !== frame && el.parentElement; el = el.parentElement) around.push([el, el.parentElement])
  const holdAll = () => around.forEach(([el, parent]) => hold(el, parent))
  holdAll()
  const later = new MutationObserver(holdAll)
  for (const [, parent] of around) later.observe(parent, { childList: true })
  return () => {
    later.disconnect()
    held.forEach((el) => el.removeAttribute('inert'))
  }
}

/**
 * A column of the frame that opens over the content and is modal meanwhile
 * (EXPERIENCE Focus management): what is around it is inert, Tab stays in it, and
 * Esc or a tap outside closes it. The focus goes to its first item, and back to
 * the button that opened it, or `toggle` where a key or a menu did. When it
 * closes because another screen came, the focus is left to that screen.
 *
 * Not a Radix dialog: the same column stands beside the content on a wider
 * screen, and what is in it stays as it is when the width changes.
 *
 * Returns what closes it.
 */
export function useModalPanel(panel: RefObject<HTMLElement | null>, { open, onClose, toggle }: {
  open: boolean
  onClose: () => void
  toggle: () => HTMLElement | null
}) {
  const latest = useRef({ onClose, toggle })
  useEffect(() => { latest.current = { onClose, toggle } })
  const asked = useRef(false)
  const close = () => {
    asked.current = true
    latest.current.onClose()
  }
  const closing = useRef(close)
  useEffect(() => { closing.current = close })

  // What opened the panel that has just closed. The focus moves once all of it is drawn: until then React puts it back where it was.
  const opener = useRef<{ from: HTMLElement | null } | null>(null)
  useLayoutEffect(() => {
    const el = panel.current
    if (!open) {
      const was = opener.current
      opener.current = null
      if (!was) return
      if (!asked.current) return leaveFocus(el)
      return (was.from?.isConnected ? was.from : latest.current.toggle())?.focus({ preventScroll: true })
    }
    const frame = el?.closest<HTMLElement>('[data-app-frame]')
    if (!el || !frame) return
    asked.current = false
    const from = document.activeElement
    opener.current = { from: from instanceof HTMLElement && from.matches('button, a') && !el.contains(from) ? from : null }
    const release = holdAround(el, frame)
    const first = tabStops(el)
    ;(first.find((stop) => !stop.hasAttribute('data-panel-close')) ?? first[0])?.focus({ preventScroll: true })
    const stopListening = listen(el, frame, () => closing.current())
    return () => {
      stopListening()
      release()
    }
  }, [panel, open])
  // It goes with its screen while it is open.
  useLayoutEffect(() => {
    const el = panel.current
    return () => { if (opener.current) leaveFocus(el, true) }
  }, [panel])
  return close
}

/** Gives the focus to the content if it was in the panel and nothing else has it. */
function leaveFocus(panel: HTMLElement | null, gone = false) {
  const at = document.activeElement
  if (!at || at === document.body || (panel?.contains(at) && (gone || panel.hasAttribute('inert')))) contentBox()?.focus({ preventScroll: true })
}

function listen(panel: HTMLElement, frame: HTMLElement, close: () => void) {
  // The click that opened it is still on its way up.
  const since = performance.now()
  // A press that starts in the panel, such as one that selects text, isn't a tap outside; nor is one that closes a menu of the panel.
  let outside = false
  const isOutside = (target: EventTarget | null) =>
    target instanceof Element && (target === frame || frame.contains(target)) && !panel.contains(target) && !target.closest('[data-message-place]')
  const onPress = (e: PointerEvent) => { outside = isOutside(e.target) && !document.querySelector('[data-radix-popper-content-wrapper]') }
  const onClick = (e: MouseEvent) => {
    if (e.timeStamp >= since && outside && isOutside(e.target)) close()
  }
  const onKey = (e: KeyboardEvent) => {
    if (e.defaultPrevented || e.isComposing) return
    if (e.key === 'Escape') {
      e.preventDefault()
      const field = fieldOf(e.target)
      if (field && panel.contains(field) && !field.matches('input:is([type="checkbox"], [type="radio"])')) return field.blur()
      return close()
    }
    if (e.key !== 'Tab' || !panel.contains(document.activeElement)) return
    const stops = tabStops(panel)
    const [first, last] = [stops[0], stops.at(-1)]
    if (document.activeElement !== (e.shiftKey ? first : last)) return
    e.preventDefault()
    ;(e.shiftKey ? last : first)?.focus()
  }
  document.addEventListener('pointerdown', onPress, true)
  document.addEventListener('click', onClick)
  // After every other listener, so that Esc first closes a menu of the panel.
  window.addEventListener('keydown', onKey)
  return () => {
    document.removeEventListener('pointerdown', onPress, true)
    document.removeEventListener('click', onClick)
    window.removeEventListener('keydown', onKey)
  }
}
