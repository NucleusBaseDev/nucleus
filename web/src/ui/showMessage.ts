import { useSyncExternalStore } from 'react'
import { announce } from './announce'

export type Message = {
  /** What happened: "FEN-260 moved to Review". */
  text: string
  /** One thing to do about it, such as Undo. The message closes first, and the focus is back where it was; run may move it on. */
  action?: {
    label: string
    run: () => void
    /** It takes back what happened: ⌘Z or Ctrl+Z outside a text field runs it, too. */
    undoes?: boolean
  }
  /** What happened also opens another view (Accept, trash): call this before navigating, and the message stays for that view. */
  staysForNextView?: boolean
  /** Something failed: a screen reader hears it at once. */
  urgent?: boolean
}

let current: Message | null = null
/** Counts the messages shown: the last one's number. */
let shown = 0
const listeners = new Set<() => void>()

function set(next: Message | null) {
  current = next
  for (const l of listeners) l()
}

/**
 * Says what just happened in the bar at the bottom of the content box
 * (ui/MessageHost.tsx), and politely to a screen reader. It replaces the
 * message before it. It has no timer: it stays until it is dismissed, its
 * action runs, or the view changes (EXPERIENCE State Patterns → Undo).
 * Returns what closes this message, and not one that replaced it.
 */
export function showMessage(message: Message): () => void {
  const id = ++shown
  set({ ...message })
  announce(message.text, message.urgent ? 'assertive' : 'polite')
  return () => {
    if (shown === id) dismissMessage()
  }
}

export function dismissMessage() {
  if (current) set(null)
}

/** The app opens another view (App.tsx). */
export function viewChanged() {
  if (current?.staysForNextView) set({ ...current, staysForNextView: false })
  else dismissMessage()
}

/** The message shown now. */
export function useMessage(): Message | null {
  return useSyncExternalStore(
    (l) => {
      listeners.add(l)
      return () => listeners.delete(l)
    },
    () => current,
  )
}
