import { useEffect, useRef } from 'react'

/** Whether a menu, picker or dialog owns the keyboard: the target is inside one, or one is open anywhere. */
export function popoverOpen(target: EventTarget | null): boolean {
  if (target instanceof Element && target.closest('[role="menu"], [role="listbox"], [role="dialog"]')) return true
  return !!document.querySelector('[role="menu"], [role="dialog"][aria-modal="true"], [role="alertdialog"]')
}

/** The field or editable text an event's target is in, if any. */
export function fieldOf(target: EventTarget | null): HTMLElement | null {
  if (!(target instanceof Element)) return null
  return target.closest<HTMLElement>('input, textarea, select, [contenteditable=""], [contenteditable="true"]')
}

/**
 * Single-key shortcuts (EXPERIENCE Interaction Primitives): C, E, S, J, K, [
 * and ] and the like fire only when focus is not in a text input, textarea,
 * contenteditable (the editor) or an open menu, and never with a modifier. A
 * check box takes no text, so they work from one.
 */
export function shortcutAllowed(e: KeyboardEvent): boolean {
  if (e.defaultPrevented || e.isComposing || e.metaKey || e.ctrlKey || e.altKey) return false
  const field = fieldOf(e.target)
  if (field && !field.matches('input[type="checkbox"]')) return false
  return !popoverOpen(e.target)
}

/**
 * Binds single-key shortcuts on the document while mounted. Keys are
 * matched case-insensitively ("c", "e", "s", "j", "k"). A handler that
 * returns false leaves the key to the page. Esc has its own order of steps
 * (features/edit/useEditMode).
 */
export function useShortcuts(map: Record<string, (e: KeyboardEvent) => unknown>) {
  const ref = useRef(map)
  useEffect(() => {
    ref.current = map
  })
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const fn = ref.current[e.key.length === 1 ? e.key.toLowerCase() : e.key]
      if (!fn) return
      if (!shortcutAllowed(e) || e.shiftKey) return
      if (fn(e) !== false) e.preventDefault()
    }
    document.addEventListener('keydown', onKey)
    return () => document.removeEventListener('keydown', onKey)
  }, [])
}

// How many screens are in edit mode: the panel shortcuts rest while any is.
let editing = 0

/** Rests the panel shortcuts until the returned function is called (edit mode). */
export function holdPanelShortcuts(): () => void {
  editing++
  return () => {
    editing--
  }
}

/** `[` (navigation) and `]` (side panel): single-key shortcuts that also rest in edit mode. */
export function usePanelShortcut(key: '[' | ']', toggle: () => void) {
  useShortcuts({
    [key]: (e) => {
      // A held key toggles once.
      if (!editing && !e.repeat) toggle()
    },
  })
}
