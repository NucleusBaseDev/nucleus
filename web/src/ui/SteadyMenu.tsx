import { DropdownMenu } from 'radix-ui'
import { useCallback, useLayoutEffect, useRef, type ComponentProps } from 'react'
import { keepMovedFocus } from './focus'

/**
 * A dropdown menu's content that stays where it opened. Radix keeps a menu
 * beside its button, so in the rail a folder or project someone else adds
 * moves the menu under the pointer, and a click lands on another item
 * (FEN-198, FEN-201). While the menu is open its button reports the place it
 * had at opening; a window resize takes the new one.
 */
export function SteadyMenuContent({ ref: outer, ...props }: ComponentProps<typeof DropdownMenu.Content>) {
  const ref = useRef<HTMLDivElement>(null)
  // DropdownMenu.Portal hands its child a ref of its own: both get the element.
  const both = useCallback(
    (el: HTMLDivElement | null) => {
      ref.current = el
      if (typeof outer === 'function') return outer(el)
      if (outer) outer.current = el
    },
    [outer],
  )
  useLayoutEffect(() => {
    // Radix names the menu by its button.
    const trigger = document.getElementById(ref.current?.getAttribute('aria-labelledby') ?? '')
    if (!trigger) return
    const measure = () => Element.prototype.getBoundingClientRect.call(trigger)
    let held = measure()
    trigger.getBoundingClientRect = () => held
    const remeasure = () => {
      held = measure()
    }
    // Capture: before Radix's own resize listener places the menu again.
    window.addEventListener('resize', remeasure, true)
    return () => {
      window.removeEventListener('resize', remeasure, true)
      delete (trigger as Partial<HTMLElement>).getBoundingClientRect
    }
  }, [])
  return <DropdownMenu.Content {...props} ref={both} onCloseAutoFocus={(e) => {
    keepMovedFocus(e)
    props.onCloseAutoFocus?.(e)
  }} />
}
