// Taking over the stored commands of tabs that are gone. A command can have
// two copies, in IndexedDB and in the synchronous backup a closing tab
// leaves: the newer one counts, and when that can't be told neither is sent.

import type { DeletionMarker, Outbox, OutboxEntry } from './outbox'
import { boundedStorage, type QueueStorage } from './queueStorage'
import { ADOPT_LOCK, tabLock, type TabLocks } from './tabLocks'

export function equivalentCopies(a: OutboxEntry, b: OutboxEntry) {
  const transient = a.state !== 'failed' && b.state !== 'failed'
  return JSON.stringify(transient ? { ...a, state: 'queued' } : a) === JSON.stringify(transient ? { ...b, state: 'queued' } : b)
}

/**
 * Which copy of a command counts for userId: the close-time backup, the
 * stored one, neither because that can't be told (uncertain), or neither
 * because the backup is another user's (foreign).
 */
export function chooseCopy(backup: OutboxEntry, stored: OutboxEntry | undefined, userId: string | undefined): 'backup' | 'stored' | 'uncertain' | 'foreign' {
  // A colliding foreign copy cannot be overwritten or used to replay.
  if (backup.userId !== userId) return stored?.userId === userId ? 'uncertain' : 'foreign'
  if (!stored) return 'backup'
  if (stored.userId !== userId) return 'uncertain'
  const a = backup.generation ?? 0, b = stored.generation ?? 0
  // An offline retry changes only the in-memory state; the queued
  // backup and IndexedDB copy can therefore have the same revision
  // but say "retrying" and "inflight". Both replay as queued.
  // Older versions lacked ordering information. Retain both until
  // they can be reconciled rather than guessing which edit won.
  if (a === b && !equivalentCopies(backup, stored)) return 'uncertain'
  return a < b ? 'stored' : 'backup'
}

/** The tab that takes over, and the session it does so for. */
export interface Adopter {
  outbox: Outbox
  storage: QueueStorage
  locks?: TabLocks
  tabId: string
  userId: string | undefined
  /** False once the session ended: nothing more may be taken or written. */
  isCurrent(): boolean
  /** Whether this tab's queue already has the command. */
  holds(commandId: string): boolean
}

type Copies = Map<string, OutboxEntry>

/** Leaves out commands with a deletion marker, and finishes the deletions no other open tab will. */
function leaveOutDeleted(a: Adopter, byId: Copies, markers: DeletionMarker[], alive: Set<string> | undefined) {
  for (const marker of markers) {
    if (marker.userId !== a.userId) continue
    const row = byId.get(marker.commandId)
    if (row && row.userId !== a.userId) continue
    byId.delete(marker.commandId)
    if (marker.tabId === a.tabId || !alive?.has(tabLock(marker.tabId))) a.storage.finishDeletion(marker)
  }
}

/** Puts the copy that counts in byId. Returns the commands that have a backup. */
function mergeBackups(a: Adopter, byId: Copies, markers: DeletionMarker[]) {
  const deletedIds = new Set(markers.filter((m) => m.userId === a.userId).map((m) => m.commandId))
  const backedUp = new Set<string>()
  for (const e of a.outbox.protected?.() ?? []) {
    if (deletedIds.has(e.commandId) && e.userId === a.userId) continue
    const copy = chooseCopy(e, byId.get(e.commandId), a.userId)
    if (copy === 'uncertain') {
      byId.delete(e.commandId)
      a.storage.setReadFailed()
    } else if (copy !== 'foreign') {
      backedUp.add(e.commandId)
      if (copy === 'backup') byId.set(e.commandId, e)
    }
  }
  return backedUp
}

async function takeOver(a: Adopter): Promise<OutboxEntry[]> {
  let stored: OutboxEntry[]
  try {
    stored = await boundedStorage(a.outbox.all())
    if (!a.isCurrent()) return []
    a.storage.setReadWorked()
  } catch {
    if (!a.isCurrent()) return []
    // A backup may be older than an inaccessible IDB copy. Keep both and
    // retry adoption later instead of replaying an uncertain payload.
    a.storage.setReadFailed()
    return []
  }
  // A tab can close before IndexedDB finishes its last write. Its
  // synchronous backup is newer than the asynchronous copy, if any.
  const byId: Copies = new Map(stored.map((e) => [e.commandId, e]))
  let backedUp: Set<string>
  try {
    const markers = a.outbox.deleted?.() ?? []
    const alive = a.locks ? new Set(await a.locks.held()) : undefined
    if (!a.isCurrent()) return []
    leaveOutDeleted(a, byId, markers, alive)
    backedUp = mergeBackups(a, byId, markers)
  } catch {
    if (!a.isCurrent()) return []
    // The unreadable backup could contain a newer version than IDB.
    a.storage.setReadFailed()
    return []
  }
  const alive = a.locks ? new Set(await a.locks.held()) : undefined
  if (!a.isCurrent()) return []
  const taken: OutboxEntry[] = []
  for (const e of byId.values()) {
    if (!a.isCurrent()) return []
    if (e.tabId === a.tabId || (alive && alive.has(tabLock(e.tabId)))) continue
    if (e.userId !== a.userId) continue
    if (a.holds(e.commandId)) continue
    e.tabId = a.tabId
    if (e.state !== 'failed' && e.state !== 'conflict') e.state = 'queued'
    e.generation = (e.generation ?? 0) + 1
    // Keep the backup current if this tab also closes during recovery.
    if (backedUp.has(e.commandId)) {
      a.storage.protect(e.commandId)
      a.storage.protectEntry(e)
    }
    await a.storage.write(() => a.outbox.put(e), e.commandId)
    if (!a.isCurrent()) return []
    taken.push(e)
  }
  return taken
}

/**
 * Takes over the user's stored commands of tabs that are gone, and stores
 * them as this tab's. Under an exclusive lock, so a command is adopted once.
 */
export function adoptStored(a: Adopter): Promise<OutboxEntry[]> {
  const run = () => takeOver(a)
  return a.locks ? a.locks.exclusive(ADOPT_LOCK, run) : run()
}
