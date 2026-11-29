import { useCallback, useEffect, useLayoutEffect, useRef, useState } from 'react'
import { fieldOf, holdPanelShortcuts, popoverOpen, useShortcuts } from '../../ui/shortcuts'

export type EditMode = ReturnType<typeof useEditMode>

/**
 * Read and edit mode of one issue or page (EXPERIENCE Read and edit mode). It
 * starts read-only unless `initial`. The Edit button or `E` enters and asks
 * for focus in the body (`focusRequest`); Done or Esc leaves, with focus on
 * the button (which commits the field it came from) and `onLeave` saving the
 * text. Esc takes one step per press: an open menu or picker closes itself;
 * then edit mode is left; outside it a field is left; else `onBack`.
 */
export function useEditMode(opts: {
  initial?: boolean
  canEnter?: () => boolean
  onEnter?: () => void
  onLeave: () => void
  onBack?: () => void
}) {
  const [editing, setEditing] = useState(opts.initial ?? false)
  const [focusRequest, setFocusRequest] = useState(0)
  const button = useRef<HTMLButtonElement>(null)
  const latest = useRef({ editing, opts })
  useLayoutEffect(() => {
    latest.current = { editing, opts }
  })

  const enter = useCallback(() => {
    const { editing, opts } = latest.current
    if (editing || opts.canEnter?.() === false) return
    opts.onEnter?.()
    setEditing(true)
    setFocusRequest((n) => n + 1)
  }, [])

  const leave = useCallback(() => {
    const { editing, opts } = latest.current
    if (!editing) return
    latest.current = { opts, editing: false }
    button.current?.focus()
    opts.onLeave()
    setEditing(false)
  }, [])

  useShortcuts({ e: enter })
  // In edit mode the panels toggle by clicking only.
  useEffect(() => (editing ? holdPanelShortcuts() : undefined), [editing])
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== 'Escape' || e.defaultPrevented || e.isComposing || e.metaKey || e.ctrlKey || e.altKey) return
      if (popoverOpen(e.target)) return
      const { editing, opts } = latest.current
      const field = fieldOf(e.target)
      if (editing) leave()
      else if (field) field.blur()
      else if (opts.onBack) opts.onBack()
      else return
      e.preventDefault()
    }
    document.addEventListener('keydown', onKey)
    return () => document.removeEventListener('keydown', onKey)
  }, [leave])

  return { editing, enter, leave, focusRequest, button }
}
