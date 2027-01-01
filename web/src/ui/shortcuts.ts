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
 * check box or radio button takes no text, so they work from one.
 */
export function shortcutAllowed(e: KeyboardEvent): boolean {
  if (e.defaultPrevented || e.isComposing || e.metaKey || e.ctrlKey || e.altKey) return false
  const field = fieldOf(e.target)
  if (field && !field.matches('input:is([type="checkbox"], [type="radio"])')) return false
  return !popoverOpen(e.target)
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

/** Whether a screen is in edit mode, where `[` and `]` rest (commands/registry). */
export const panelShortcutsHeld = () => editing > 0
