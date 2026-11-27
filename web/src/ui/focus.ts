import { useEffect, type RefObject } from 'react'

/**
 * Focus hand-off across a navigation (EXPERIENCE Focus management: after
 * sign-in or the wizard, focus moves to the landing screen's h1).
 */
let pending = false

export function requestHeadingFocus() {
  pending = true
}

/** Focuses ref (an h1 with tabIndex -1) once, when a hand-off is pending. */
export function useHeadingFocus(ref: RefObject<HTMLElement | null>) {
  useEffect(() => {
    if (pending && ref.current) {
      pending = false
      ref.current.focus()
    }
  })
}
