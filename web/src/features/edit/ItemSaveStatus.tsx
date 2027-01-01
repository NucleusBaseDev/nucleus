import { useEffect, type ReactNode } from 'react'
import { announce } from '../../ui/announce'
import { DateText } from '../../ui/DateText'
import { useIsPhone } from '../../ui/useIsPhone'
import status from '../../ui/saveStatus.module.css'

/**
 * What an item's bar says about saving: a dot, then the words (EXPERIENCE Save
 * status). On the phone the dot stands alone while all is well, its words for
 * screen readers only; trouble keeps its words, on a line of its own under the
 * bar, and is announced. `children` are what can be done about it.
 */
export function ItemSaveStatus({ state, text, savedAt, note = false, children }: {
  state: string
  text: string
  /** When the shown save was made: written after the words. */
  savedAt?: number
  /** The words are news, such as a saved version: the phone shows them for as long as they last. */
  note?: boolean
  children?: ReactNode
}) {
  const phone = useIsPhone()
  // A newer version's notice ("paused") speaks for itself.
  const trouble = state === 'offline' || state === 'error'
  useEffect(() => {
    if (phone && trouble) announce(text)
  }, [phone, trouble, text])
  return (
    <p className={status.saveStatus} data-state={state} data-note={note || undefined} data-testid="save-status">
      <i aria-hidden="true" />
      <span className={status.words}>{text}{savedAt !== undefined && <span data-wide-only=""> · <DateText at={savedAt} /></span>}</span>
      {children}
    </p>
  )
}
