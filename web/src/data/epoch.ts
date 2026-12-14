// A tab is bound to its first data epoch until it reloads. A delayed response
// from that tab must never change the epoch used to send its pending edits.
export const epochHeader = 'X-Nucleus-Data-Epoch'
const key = 'nucleus:data-epoch'
let bound: string | undefined
let stale = false
let legacy = false
let invalidate: ((outgoing?: string) => void) | undefined

function storedEpoch() {
  try { return localStorage.getItem(key) } catch { return null }
}

export function onDataRestore(handler: (outgoing?: string) => void) {
  invalidate = handler
  const changed = (event: StorageEvent) => {
    if (event.key === key && event.newValue && event.newValue === storedEpoch() && bound) observeEpoch(event.newValue)
  }
  window.addEventListener('storage', changed)
  return () => window.removeEventListener('storage', changed)
}

// Capture shared state before sending. A first response can be delayed past
// another tab's restore. Epochs are identities, not ordered timestamps.
export function epochObserver() {
  const atStart = storedEpoch()
  return (epoch?: string | null, neverRestored = false) => observeEpoch(epoch, neverRestored, atStart)
}

export function observeEpoch(epoch?: string | null, neverRestored = false, atStart = storedEpoch()): boolean {
  if (stale) return false
  if (!epoch) return true
  const previous = storedEpoch()
  if (previous && previous !== atStart && previous !== epoch) {
    // Never publish a response older than the shared update. An unbound
    // tab has no proven outgoing epoch, so reload without deleting drafts.
    if (bound !== previous) {
      stale = true
      invalidate?.(bound)
    }
    return false
  }
  if (!bound) legacy = neverRestored
  bound ??= previous ?? epoch
  if (previous !== epoch && (!previous || previous === bound)) {
    try { localStorage.setItem(key, epoch) } catch { /* Durable records also carry the epoch. */ }
  }
  if (bound === epoch && (!previous || previous === epoch)) return true
  stale = true
  invalidate?.(bound)
  return false
}

export function allowLegacyEdits() { return legacy && !stale }
export function dataEpoch() { return bound }
export function tabRestoring() { return stale }

// Also check shared storage synchronously. A background tab might not yet
// have processed its storage event when an async write resumes.
export function canWrite() {
  const shared = storedEpoch()
  return !stale && (!bound || !shared || shared === bound)
}
