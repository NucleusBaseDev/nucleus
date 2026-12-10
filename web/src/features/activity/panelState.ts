import { useSyncExternalStore } from 'react'

// Whether the Activity panel is open over the current screen (one per tab).
let open = false
const listeners = new Set<() => void>()

export function setActivityPanel(next: boolean) {
  if (next === open) return
  open = next
  for (const l of listeners) l()
}

export function useActivityPanel(): [boolean, (open: boolean) => void] {
  const value = useSyncExternalStore(
    (fn) => {
      listeners.add(fn)
      return () => listeners.delete(fn)
    },
    () => open,
  )
  return [value, setActivityPanel]
}
