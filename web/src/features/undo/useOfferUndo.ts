import { useCallback, useEffect } from 'react'
import { useKb } from '../../data/kbHooks'
import type { Undo } from '../../data/undo'
import { announce } from '../../ui/announce'
import { showMessage } from '../../ui/showMessage'
import { focusWhenShown, watchUser } from './focusWhenShown'

export type Offer = {
  /** What happened: "FEN-260 moved to Review". */
  text: string
  /** What the Undo takes back, as "{verb} undone" says it. */
  verb?: string
  /** What happened also opens another view: the message stays for it. */
  staysForNextView?: boolean
  /** Runs once it is taken back, such as opening the folder that holds it again. */
  onUndone?: () => void
  /** What went with the change and isn't in it, such as a comment: taken back with it, whatever the user does meanwhile. */
  alsoUndo?: () => void
  /** The server refused the change, after the message about it has closed. */
  onRefused?: () => void
  /** The row or card that gets the focus after Undo, if the view shows it. */
  find: () => HTMLElement | null
}

/**
 * Offers Undo after a status change, a move or trash (EXPERIENCE State
 * Patterns → Undo). Give it the change to make, or the undo of one the server
 * has already made. A change that leaves everything as it was shows nothing.
 */
export function useOfferUndo() {
  const kb = useKb()
  return useCallback((change: (() => void) | Undo, { text, verb = 'Move', staysForNextView, onUndone, alsoUndo, onRefused, find }: Offer) => {
    const undo = typeof change === 'function' ? kb.undo.record(change) : change
    if (!undo) return
    const run = async () => {
      // It may wait for the server: whoever goes on meanwhile keeps the focus, and the message of a newer change.
      const wentOn = watchUser()
      const { undone, changed, newer } = await kb.undo.run(undo)
      const away = wentOn()
      if (undone.length) alsoUndo?.()
      if (undone.length && !away) {
        onUndone?.()
        focusWhenShown(find)
      }
      if (changed.length && newer) return
      if (changed.length) showMessage({ text: changedText(changed, undone.length > 0) })
      else if (undone.length) announce(`${verb} undone`)
    }
    // A change the server refused snaps back, and its row says why.
    const close = showMessage({ text, staysForNextView, action: { label: 'Undo', undoes: true, run: () => void run() } })
    undo.onRefused = () => {
      close()
      onRefused?.()
    }
  }, [kb])
}

function changedText(names: string[], rest: boolean) {
  const were = names.length === 1 ? 'was' : 'were'
  return `${names.join(', ')} ${were} changed in the meantime. ${rest ? 'Everything else was undone.' : 'Nothing was undone.'}`
}

/** Says why the server refused an undo, also one that waited while offline. */
export function useUndoRefusals(orgId: string) {
  const kb = useKb()
  useEffect(
    () =>
      kb.undo.onRefused((e) => {
        if (e.orgId !== orgId) return
        showMessage({ text: e.changed ? changedText([e.label], false) : `Couldn’t undo the change to ${e.label}. ${e.message}`, urgent: true })
      }),
    [kb, orgId],
  )
}
