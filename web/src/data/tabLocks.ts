// Which tabs are open, through Web Locks. The lock names are shared with tabs
// that still run an older version of the app: never change them.

/**
 * Which tabs are alive, through Web Locks: each tab holds `nucleus-tab:<id>`
 * while it is open. Commands of a tab whose lock is gone are adopted by one
 * other tab, under an exclusive lock.
 */
export interface TabLocks {
  /** Holds the lock named for as long as the page lives. */
  hold(name: string): void
  /** Names of every lock held now (all tabs). */
  held(): Promise<string[]>
  /** Runs fn holding the exclusive lock named. */
  exclusive<T>(name: string, fn: () => Promise<T>): Promise<T>
}

/** The lock a tab holds while it is open. */
export const tabLock = (id: string) => `nucleus-tab:${id}`

/** Held while stored commands are taken over or removed: one tab at a time. */
export const ADOPT_LOCK = 'nucleus-outbox-adopt'

/** navigator.locks as TabLocks, or undefined where the browser has none. */
export function webLocks(): TabLocks | undefined {
  const locks = typeof navigator !== 'undefined' ? navigator.locks : undefined
  if (!locks) return undefined
  return {
    hold: (name) => void locks.request(name, () => new Promise(() => {})),
    held: async () => {
      const q = await locks.query()
      return [...(q.held ?? []), ...(q.pending ?? [])].map((l) => l.name ?? '')
    },
    exclusive: (name, fn) => locks.request(name, fn) as Promise<never>,
  }
}
