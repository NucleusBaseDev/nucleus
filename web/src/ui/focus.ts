import { useEffect, type RefObject } from 'react'

/**
 * Focus hand-off across a navigation (EXPERIENCE Focus management: after
 * sign-in or the wizard, focus moves to the landing screen's h1).
 */
let pending = false

export function requestHeadingFocus() {
  pending = true
}

function focusPending(ref: RefObject<HTMLElement | null>) {
  if (pending && ref.current) {
    pending = false
    ref.current.focus()
  }
}

/** Focuses ref (an h1 with tabIndex -1) once, when a hand-off is pending. */
export function useHeadingFocus(ref: RefObject<HTMLElement | null>) {
  useEffect(() => {
    focusPending(ref)
  })
}

/** For screens whose heading is present on mount: never consume another screen's hand-off during a later render. */
export function useInitialHeadingFocus(ref: RefObject<HTMLElement | null>) {
  useEffect(() => focusPending(ref), [ref])
}
