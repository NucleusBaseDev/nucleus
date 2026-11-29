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
 * Single-key shortcuts (EXPERIENCE Interaction Primitives): C, E, S, J, K and
 * the like fire only when focus is not in a text input, textarea,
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
 * matched case-insensitively ("c", "e", "s", "j", "k"). Esc has its own
 * order of steps (features/edit/useEditMode).
 */
export function useShortcuts(map: Record<string, (e: KeyboardEvent) => void>) {
  const ref = useRef(map)
  useEffect(() => {
    ref.current = map
  })
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const fn = ref.current[e.key.length === 1 ? e.key.toLowerCase() : e.key]
      if (!fn) return
      if (!shortcutAllowed(e) || e.shiftKey) return
      e.preventDefault()
      fn(e)
    }
    document.addEventListener('keydown', onKey)
    return () => document.removeEventListener('keydown', onKey)
  }, [])
}

/** Panel shortcuts remain available while typing without taking bold or other editor keys. */
export function usePanelShortcut(key: 'l' | 'r', toggle: () => void) {
  const ref = useRef(toggle)
  useEffect(() => { ref.current = toggle })
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const mac = /Mac|iPhone|iPad/.test(navigator.platform)
      if (e.defaultPrevented || e.isComposing || !e.shiftKey || !e.altKey || (mac ? !e.metaKey || e.ctrlKey : !e.ctrlKey || e.metaKey) || e.code !== `Key${key.toUpperCase()}`) return
      e.preventDefault()
      ref.current()
    }
    document.addEventListener('keydown', onKey)
    return () => document.removeEventListener('keydown', onKey)
  }, [key])
}
