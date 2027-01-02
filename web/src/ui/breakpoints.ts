import { useSyncExternalStore } from 'react'

/**
 * The widths where the layout changes (EXPERIENCE Responsive), in CSS px: the
 * one place the code names them. The style sheets write the same numbers, for a
 * media query can't read a token.
 */
export const PHONE = '(width < 600px)'
export const TABLET = '(600px <= width <= 1024px)'

/** Whether the window matches a media query, followed as it changes. */
export function useMedia(query: string) {
  return useSyncExternalStore(
    (fn) => {
      const m = window.matchMedia?.(query)
      m?.addEventListener('change', fn)
      return () => m?.removeEventListener('change', fn)
    },
    () => !!window.matchMedia?.(query).matches,
  )
}
