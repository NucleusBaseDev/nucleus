import { useSyncExternalStore } from 'react'

const PHONE = '(width < 600px)'

/** True below 600 CSS px, where the phone layout applies (EXPERIENCE Responsive). */
export function useIsPhone() {
  return useSyncExternalStore(
    (fn) => {
      const m = window.matchMedia?.(PHONE)
      m?.addEventListener('change', fn)
      return () => m?.removeEventListener('change', fn)
    },
    () => !!window.matchMedia?.(PHONE).matches,
  )
}
