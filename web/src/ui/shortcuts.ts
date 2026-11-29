import { useEffect, useRef } from 'react'

/**
 * Single-key shortcuts (EXPERIENCE Interaction Primitives): C, S, J, K and
 * the like fire only when focus is not in a text input, textarea,
 * contenteditable (the editor) or an open menu, and never with a modifier.
 */
export function shortcutAllowed(e: KeyboardEvent): boolean {
  if (e.defaultPrevented || e.isComposing || e.metaKey || e.ctrlKey || e.altKey) return false
  const t = e.target instanceof Element ? e.target : null
  if (t?.closest('input, textarea, select, [contenteditable=""], [contenteditable="true"], [role="menu"], [role="listbox"], [role="dialog"]')) return false
  // An open menu or dialog anywhere owns the keyboard.
  if (document.querySelector('[role="menu"], [role="dialog"][aria-modal="true"], [role="alertdialog"]')) return false
  return true
}

/** Esc for "leave this view": the same guard (no modifiers, not typing, no open menu or dialog). */
export function escapeAllowed(e: KeyboardEvent): boolean {
  if (e.key !== 'Escape' || e.defaultPrevented) return false
  return shortcutAllowed(e)
}

/**
 * Binds single-key shortcuts on the document while mounted. Keys are
 * matched case-insensitively ("c", "s", "j", "k", "Escape").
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
      if (e.key === 'Escape' ? !escapeAllowed(e) : !shortcutAllowed(e) || e.shiftKey) return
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
