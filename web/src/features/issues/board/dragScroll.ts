/** The pointer this close to a side scrolls what it is over, by this much at a time. */
const EDGE_PX = 40
const STEP_PX = 14

/**
 * Scrolls the board while a card is dragged near a side: the tabs when the
 * pointer is over them (phone), else the columns. Call `follow` on each move;
 * `scrolled` hears of each step the tabs make while the pointer is still.
 */
export function createDragScroll() {
  let frame: number | undefined
  const stop = () => {
    if (frame !== undefined) cancelAnimationFrame(frame)
    frame = undefined
  }
  const follow = (x: number, y: number, bar: HTMLElement | null, columns: HTMLElement | null, scrolled: (x: number, y: number) => void) => {
    stop()
    const b = bar?.getBoundingClientRect()
    if (bar && b && x >= b.left && x <= b.right && y >= b.top && y <= b.bottom) {
      const step = x < b.left + EDGE_PX ? -STEP_PX : x > b.right - EDGE_PX ? STEP_PX : 0
      if (!step) return
      // Keep scrolling even while the held finger is still. Re-hit-test
      // after every scroll so the highlighted tab follows the content.
      const scroll = () => {
        const before = bar.scrollLeft
        bar.scrollLeft += step
        scrolled(x, y)
        frame = bar.scrollLeft !== before ? requestAnimationFrame(scroll) : undefined
      }
      frame = requestAnimationFrame(scroll)
      return
    }
    // Near the board's sides, the columns scroll.
    if (!columns) return
    const bounds = columns.getBoundingClientRect()
    if (x < bounds.left + EDGE_PX) columns.scrollLeft -= STEP_PX
    else if (x > bounds.right - EDGE_PX) columns.scrollLeft += STEP_PX
  }
  return { follow, stop }
}
