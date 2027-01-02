import { useSyncExternalStore } from 'react'

/** Which keyboard surface is open: the command palette, the shortcut list, or neither. */
export type Surface = 'palette' | 'shortcuts' | null

let open: Surface = null
const listeners = new Set<() => void>()

export function setSurface(next: Surface) {
  if (next === open) return
  open = next
  for (const l of listeners) l()
}

export const openPalette = () => setSurface('palette')
export const openShortcuts = () => setSurface('shortcuts')

export function useSurface(): Surface {
  return useSyncExternalStore(
    (l) => {
      listeners.add(l)
      return () => listeners.delete(l)
    },
    () => open,
    () => open,
  )
}

export const usePaletteOpen = () => useSurface() === 'palette'
