import { useEffect, useLayoutEffect, type MouseEvent, type RefObject } from 'react'
import { contentBox } from './contentBox'

/**
 * Focus hand-off across a navigation (EXPERIENCE Focus management: after
 * sign-in or the wizard, focus moves to the landing screen's h1).
 */
let pending = false

export function requestHeadingFocus() {
  pending = true
}

/** requestHeadingFocus for a link, unless the click opens it elsewhere, such as in a new tab. */
export function requestHeadingFocusFrom(e: MouseEvent) {
  if (!e.metaKey && !e.ctrlKey && !e.shiftKey && !e.altKey) requestHeadingFocus()
}

/** Withdraws a hand-off whose navigation waits for an answer; says whether there was one, to ask again when it goes on. */
export function holdHeadingFocus() {
  const held = pending
  pending = false
  return held
}

function focusPending(ref: RefObject<HTMLElement | null>) {
  if (pending && ref.current) {
    pending = false
    ref.current.focus()
  }
}

/** Focuses ref (an h1 with tabIndex -1) once, when a hand-off is pending. A screen that is about to go is not `open`: the hand-off is for the next one. */
export function useHeadingFocus(ref: RefObject<HTMLElement | null>, open = true) {
  useEffect(() => {
    if (open) focusPending(ref)
  })
}

/** For screens whose heading is present on mount: never consume another screen's hand-off during a later render. */
export function useInitialHeadingFocus(ref: RefObject<HTMLElement | null>) {
  useEffect(() => focusPending(ref), [ref])
}

/** The element that took focus last, also when it is gone from the page. */
let lastFocused: Element | null = null
if (typeof document !== 'undefined') {
  document.addEventListener('focusin', (e) => { lastFocused = e.target as Element }, true)
}

/** Whether el is in the menu, or in a submenu that opened from it. */
function inMenu(menu: Element, el: Element) {
  if (menu.contains(el)) return true
  // Radix names a submenu by the item that opens it.
  const opener = el.closest('[role="menu"]')?.getAttribute('aria-labelledby')
  return !!opener && !!menu.querySelector(`#${CSS.escape(opener)}`)
}

/**
 * Whether el is the dialog the menu's button is in: it holds the focus for a
 * moment when the menu goes. A popover doesn't name its button; a dialog that
 * opened since would have the focus on something in it, not on itself.
 */
function aroundMenu(menu: Element, el: Element) {
  const button = menu.getAttribute('aria-labelledby')
  return el.matches('[role="dialog"]') && (!button || el.contains(document.getElementById(button)))
}

/**
 * Whether something else took focus since a menu closed; e is its
 * onCloseAutoFocus event. Radix gives focus back a moment after the menu is
 * gone. By then the user may have opened another menu, which would close if
 * focus left it (FEN-224). What has focus now can't tell: if that menu has
 * closed too, nothing has. `from` is the menu's own button, which doesn't
 * count as something else.
 */
export function focusMovedOn(e: Event, from?: Element | null) {
  const menu = e.target as Element
  return !!lastFocused && lastFocused !== from && !inMenu(menu, lastFocused) && !aroundMenu(menu, lastFocused)
}

/** A menu's onCloseAutoFocus: focus returns to its button, unless it has moved on. */
export function keepMovedFocus(e: Event) {
  if (focusMovedOn(e)) e.preventDefault()
}

/** A button that goes away by itself while it has the focus gives it to `next`, else to the content box, where the keys scroll. */
export function useKeepFocus(button: RefObject<HTMLElement | null>, next?: RefObject<HTMLElement | null>) {
  useLayoutEffect(() => {
    const el = button.current
    // Read only when the button goes: `next` may mount after it, or be made again.
    const target = () => next?.current
    return () => {
      if (!el || el !== document.activeElement) return
      const to = target()
      ;(to?.isConnected ? to : contentBox())?.focus({ preventScroll: true })
    }
  }, [button, next])
}
