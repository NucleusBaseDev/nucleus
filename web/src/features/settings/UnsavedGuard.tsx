import { useBlocker, type ShouldBlockFn } from '@tanstack/react-router'
import { useCallback, useRef } from 'react'
import { Confirm } from '../../ui/Confirm'
import { contentBox } from '../../ui/contentBox'
import { holdHeadingFocus, requestHeadingFocus } from '../../ui/focus'
import { hasUnsaved } from './unsaved'

/**
 * Asks before changes that aren't saved are lost (EXPERIENCE Settings area):
 * for every way out of the open screen in the app, Back included. Closing the
 * tab asks with the browser's own words.
 */
export function UnsavedGuard() {
  const held = useRef<{ from: Element | null; heading: boolean }>({ from: null, heading: false })
  const leaving = useRef(false)
  const shouldBlockFn = useCallback<ShouldBlockFn>(({ next }) => {
    // Signed out: there is nothing left to save with.
    if (!hasUnsaved() || next.pathname === '/login') return false
    leaving.current = false
    held.current = { from: document.activeElement, heading: holdHeadingFocus() }
    return true
  }, [])
  const blocker = useBlocker({ shouldBlockFn, enableBeforeUnload: hasUnsaved, withResolver: true })
  if (blocker.status !== 'blocked') return null
  return (
    <Confirm
      title="Leave without saving?"
      testId="unsaved-dialog"
      action="Discard changes"
      returnFocus={() => {
        const { from } = held.current
        // What was pressed may be gone, with the menu it was in.
        if (!leaving.current) return from instanceof HTMLElement && from.isConnected ? from.focus() : contentBox()?.focus()
        // The screen that opened has taken the focus, or else its content gets it.
        if (document.activeElement === document.body) contentBox()?.focus()
      }}
      onCancel={blocker.reset}
      onConfirm={() => {
        leaving.current = true
        if (held.current.heading) requestHeadingFocus()
        blocker.proceed()
      }}
    >
      What you changed on this screen isn’t saved yet.
    </Confirm>
  )
}
