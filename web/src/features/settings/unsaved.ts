import { useLayoutEffect } from 'react'

/** The fields and editors on the screen that hold something not saved yet. */
const holders = new Set<object>()

export const hasUnsaved = () => holders.size > 0

/** While `unsaved`, leaving the screen asks first (UnsavedGuard.tsx). */
export function useUnsaved(unsaved: boolean) {
  useLayoutEffect(() => {
    if (!unsaved) return
    const holder = {}
    holders.add(holder)
    return () => {
      holders.delete(holder)
    }
  }, [unsaved])
}
