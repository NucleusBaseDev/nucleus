/** How long a row may take to be drawn in its old place again. */
const WAIT_MS = 2000

/** Calls `act` when the user presses a key or points at something. Returns what stops it. */
function onUser(act: () => void) {
  const stop = new AbortController()
  const at = { capture: true, signal: stop.signal }
  document.addEventListener('keydown', (e) => { if (!e.repeat) act() }, at)
  document.addEventListener('pointerdown', act, at)
  return () => stop.abort()
}

/** Watches from now on. The result says, once, whether the user went on with something else. */
export function watchUser(): () => boolean {
  const start = document.activeElement
  let acted = false
  const stop = onUser(() => { acted = true })
  return () => {
    stop()
    const at = document.activeElement
    return acted || (at !== start && at !== document.body)
  }
}

/**
 * Moves the focus to a row that is about to be drawn, or drawn anew somewhere
 * else, and keeps it there while that happens. It gives up when the user does
 * something, when something else takes the focus, or after a moment.
 */
export function focusWhenShown(find: () => HTMLElement | null) {
  const start = document.activeElement
  let row: HTMLElement | null = null
  const look = () => {
    const at = document.activeElement
    const next = find()
    if (at && at !== document.body && at !== start && at !== row && at !== next) return stop()
    row = next ?? row
    if (next && at !== next) next.focus()
  }
  const observer = new MutationObserver(look)
  const timer = setTimeout(() => stop(), WAIT_MS)
  function stop() {
    clearTimeout(timer)
    observer.disconnect()
    unwatch()
  }
  const unwatch = onUser(stop)
  observer.observe(document.body, { childList: true, subtree: true })
  look()
}
