/** On a touch screen, a card or row held this long without moving counts as held (EXPERIENCE Board card). */
export const HOLD_MS = 300
/** The pointer moves this far before a press becomes a drag, a swipe or a scroll. */
export const MOVE_START_PX = 6
/** The touch's own end follows the pointer's within this time. */
const TOUCH_END_MS = 400

/**
 * Cancels the end of the touch that was just let go, so that it brings no
 * mouse events or click to take focus out of the menu that the hold opened.
 */
export function swallowTouchEnd() {
  const swallow = (e: TouchEvent) => e.preventDefault()
  window.addEventListener('touchend', swallow, { once: true, passive: false, capture: true })
  window.setTimeout(() => window.removeEventListener('touchend', swallow, { capture: true }), TOUCH_END_MS)
}
