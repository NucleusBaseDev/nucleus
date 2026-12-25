import { useEffect, useRef, useState, type PointerEvent as ReactPointerEvent } from 'react'
import { HOLD_MS, MOVE_START_PX, swallowTouchEnd } from '../touchHold'

/**
 * A long press on a touch screen: `onHold` hears of a finger held still and
 * let go. `held` is true from when the hold counts until then. A finger that
 * moves scrolls the page instead, before the hold or after it.
 */
export function useTouchHold(onHold: () => void) {
  const [held, setHeld] = useState(false)
  const cancel = useRef<(() => void) | undefined>(undefined)
  useEffect(() => () => cancel.current?.(), [])

  const press = (e: ReactPointerEvent<HTMLElement>) => {
    cancel.current?.()
    if (e.pointerType !== 'touch') return
    const { clientX, clientY } = e
    const listeners = new AbortController()
    const { signal } = listeners
    let counts = false
    const timer = window.setTimeout(() => {
      counts = true
      setHeld(true)
    }, HOLD_MS)
    const end = () => {
      window.clearTimeout(timer)
      listeners.abort()
      cancel.current = undefined
      setHeld(false)
    }
    cancel.current = end
    window.addEventListener('pointermove', (m) => {
      if (Math.hypot(m.clientX - clientX, m.clientY - clientY) >= MOVE_START_PX) end()
    }, { signal })
    window.addEventListener('pointercancel', end, { signal })
    window.addEventListener('pointerup', () => {
      end()
      if (!counts) return
      swallowTouchEnd()
      onHold()
    }, { signal })
  }
  return { held, press }
}
