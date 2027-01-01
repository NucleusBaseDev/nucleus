import { useSyncExternalStore } from 'react'
import { localToday } from './dates'

// The one clock behind every date on the screen: a single timer, which runs while
// something listens. It also wakes at local midnight, when "Today" becomes
// "Yesterday", and when the tab is looked at again after its timer was held back.

/** How late "5 min ago" may be. */
const TICK_MS = 30_000

const listeners = new Set<() => void>()
let timer: ReturnType<typeof setTimeout> | undefined

function wait() {
  const now = new Date()
  const midnight = new Date(now.getFullYear(), now.getMonth(), now.getDate() + 1).getTime() - now.getTime()
  timer = setTimeout(tick, Math.min(TICK_MS, Math.max(1, midnight)))
}

function tick() {
  clearTimeout(timer)
  wait()
  for (const listener of [...listeners]) listener()
}

function onVisible() {
  if (document.visibilityState === 'visible') tick()
}

function subscribe(listener: () => void) {
  if (!listeners.size) {
    wait()
    document.addEventListener('visibilitychange', onVisible)
    window.addEventListener('focus', onVisible)
  }
  listeners.add(listener)
  return () => {
    listeners.delete(listener)
    if (listeners.size) return
    clearTimeout(timer)
    document.removeEventListener('visibilitychange', onVisible)
    window.removeEventListener('focus', onVisible)
  }
}

/** What `read` makes of the time now. The component renders again only when that changes, not at every tick. */
export function useNow<T extends string | number | boolean>(read: (now: Date) => T): T {
  return useSyncExternalStore(subscribe, () => read(new Date()))
}

/** The viewer's local date, YYYY-MM-DD, which changes at midnight. */
export const useToday = () => useNow(localToday)
