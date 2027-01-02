import { useLayoutEffect, useRef } from 'react'

/**
 * A section's add button stands in the section's head once there is something
 * in it, and until then in the issue's one line of add buttons (FEN-328). The
 * move makes the button anew: this gives the new one the focus the old one
 * had. Put `props` on an element around the button.
 */
export function useAddButton<E extends HTMLElement = HTMLSpanElement>(inSection: boolean) {
  const around = useRef<E>(null)
  const focused = useRef(false)
  const focus = () => around.current?.querySelector('button')?.focus()
  useLayoutEffect(() => {
    // React tells no blur for a button it takes away.
    if (focused.current && (!document.activeElement || document.activeElement === document.body)) focus()
  }, [inSection])
  const props = {
    ref: around,
    onFocus: () => { focused.current = true },
    onBlur: () => { focused.current = false },
  }
  return { props, focus }
}
