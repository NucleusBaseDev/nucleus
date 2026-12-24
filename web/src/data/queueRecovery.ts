// What the storage notice offers when stored edits can't be read or trusted:
// every readable copy, the pairs that disagree, and the damaged records. Only
// the signed-in user's, and nothing is removed before it was exported.

import type { Conflict, DamagedBackup, Outbox, OutboxEntry } from './outbox'
import { equivalentCopies } from './queueAdoption'
import { boundedStorage, type QueueStorage } from './queueStorage'
import { ADOPT_LOCK, tabLock, type TabLocks } from './tabLocks'

export type DivergentCopies = { backup: OutboxEntry; outbox: OutboxEntry }
export type RecoveryCopy = { source: 'backup' | 'outbox' | 'memory'; entry: OutboxEntry } | { source: 'conflict'; entry: Conflict }

/** The queue, as far as recovery reads it. The functions answer for the moment they are called. */
export interface RecoverySource {
  outbox: Outbox
  storage: QueueStorage
  locks?: TabLocks
  tabId: string
  userId(): string | undefined
  session(): number
  entries(): readonly OutboxEntry[]
}

/** Read every accessible copy for the current user without reconciling it. */
export async function recoveryCopies(q: RecoverySource): Promise<RecoveryCopy[]> {
  const userId = q.userId()
  if (!userId) return []
  const copies: RecoveryCopy[] = []
  try {
    for (const entry of (q.outbox.accessibleProtected?.() ?? q.outbox.protected?.() ?? [])) if (entry.userId === userId) copies.push({ source: 'backup', entry })
  } catch { /* The other store can still be recovered. */ }
  for (const entry of q.entries()) if (entry.userId === userId) copies.push({ source: 'memory', entry: structuredClone(entry) })
  let timer: ReturnType<typeof setTimeout> | undefined
  try {
    const stored = await Promise.race([
      q.outbox.all(),
      new Promise<OutboxEntry[]>((_, reject) => { timer = setTimeout(() => reject(new Error('storage read timed out')), 3000) }),
    ])
    for (const entry of stored) if (entry.userId === userId) copies.push({ source: 'outbox', entry })
  } catch { /* A synchronous backup remains useful even if IndexedDB is blocked. */ }
  finally { clearTimeout(timer) }
  try {
    for (const entry of await boundedStorage(q.outbox.conflicts())) if (entry.userId === userId) copies.push({ source: 'conflict', entry })
  } catch { /* Other accessible copies are still useful. */ }
  return q.userId() === userId ? copies : []
}

/** Only same-user, inactive-tab pairs may be offered for explicit recovery. */
export async function divergentCopies(q: RecoverySource): Promise<DivergentCopies[]> {
  const userId = q.userId(), session = q.session()
  if (!userId) return []
  const backups = q.outbox.accessibleProtected?.() ?? q.outbox.protected?.() ?? []
  const rows = await boundedStorage(q.outbox.all())
  const alive = q.locks ? new Set(await boundedStorage(q.locks.held())) : undefined
  if (q.session() !== session || q.userId() !== userId) return []
  return backups.flatMap((backup) => {
    const row = rows.find((e) => e.commandId === backup.commandId)
    if (!row || backup.userId !== userId || row.userId !== userId ||
        (row.generation ?? 0) !== (backup.generation ?? 0) || equivalentCopies(backup, row) ||
        q.entries().some((e) => e.commandId === row.commandId) ||
        alive?.has(tabLock(row.tabId)) || alive?.has(tabLock(backup.tabId))) return []
    return [{ backup, outbox: row }]
  })
}

/** Tombstones both copies of each exported pair, unless one changed since. */
export function discardDivergent(q: RecoverySource, copies: DivergentCopies[]): Promise<void> {
  const session = q.session()
  const discard = async () => {
    const current = await divergentCopies(q)
    if (q.session() !== session || !q.outbox.markDeleted) throw new Error('session changed or deletion unavailable')
    for (const pair of copies) {
      if (!current.some((candidate) => JSON.stringify(candidate) === JSON.stringify(pair))) throw new Error('copies changed')
    }
    for (const pair of copies) {
      const marker = { commandId: pair.backup.commandId, userId: pair.backup.userId, tabId: q.tabId }
      q.outbox.markDeleted(marker)
      q.storage.finishDeletion(marker)
    }
  }
  return q.locks ? q.locks.exclusive(ADOPT_LOCK, discard) : discard()
}

/** Raw damaged backups are exposed only when a durable same-user command proves ownership. */
export async function damagedBackups(q: RecoverySource): Promise<DamagedBackup[]> {
  const userId = q.userId()
  if (!userId || !q.outbox.damaged) return []
  const damaged = q.outbox.damaged()
  let timer: ReturnType<typeof setTimeout> | undefined
  let stored: OutboxEntry[]
  try {
    stored = await Promise.race([
      q.outbox.all(),
      new Promise<OutboxEntry[]>((_, reject) => { timer = setTimeout(() => reject(new Error('storage read timed out')), 3000) }),
    ])
  } finally { clearTimeout(timer) }
  if (q.userId() !== userId) return []
  const alive = q.locks ? new Set(await q.locks.held()) : undefined
  if (q.userId() !== userId) return []
  return damaged.flatMap((b) => {
    const entry = stored.find((e) => e.commandId === b.commandId && e.userId === userId)
    // Never resolve a deletion on behalf of another live tab.
    if (b.kind === 'deletion' && entry && entry.tabId !== q.tabId && alive?.has(tabLock(entry.tabId))) return []
    return entry ? [{ ...b, entry }] : []
  })
}

/** Removes the exported damaged records, unless one changed since; `owned` is what damagedBackups() says now. */
export function removeDamaged(q: RecoverySource, backups: DamagedBackup[], owned: DamagedBackup[]) {
  if (!q.outbox.removeDamaged) throw new Error('removal unavailable')
  for (const backup of backups) {
    if (!owned.some((b) => b.commandId === backup.commandId && b.raw === backup.raw && b.kind === backup.kind && JSON.stringify(b.entry) === JSON.stringify(backup.entry))) throw new Error('backup changed or ownership is unavailable')
  }
  for (const backup of backups) {
    if (backup.kind === 'deletion') {
      // A damaged tombstone may represent an acknowledged or discarded
      // command. Never remove it and replay the uncertain command.
      const userId = q.userId()
      if (!q.outbox.markDeleted || !userId) throw new Error('deletion protection unavailable')
      const marker = { commandId: backup.commandId, userId, tabId: q.tabId }
      q.outbox.markDeleted(marker)
      q.storage.awaitDeletion(marker)
    } else q.outbox.removeDamaged(backup)
  }
}
