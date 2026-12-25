import { useRef } from 'react'
import { keepMovedFocus, requestHeadingFocus } from '../../../ui/focus'
import type { Leave } from './MenuEntry'

/** A destination chosen in a menu takes focus (its h1), not the menu's button. A click that opens it elsewhere (a modifier key, another button) changes nothing here. */
export function useLeaveMenu() {
  const leaving = useRef(false)
  const leave: Leave = (e) => {
    if (e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return
    leaving.current = true
    requestHeadingFocus()
  }
  const onCloseAutoFocus = (e: Event) => {
    if (!leaving.current) return keepMovedFocus(e)
    leaving.current = false
    e.preventDefault()
  }
  return { leave, onCloseAutoFocus }
}
