// How the queue keeps its commands in the outbox: writes in order, the
// synchronous backup of what a closing tab could lose, deletion markers, and
// what could not be stored. The queue owns the commands; this owns only what
// is known about their stored copies.

import type { DeletionMarker, EntryState, Outbox, OutboxEntry } from './outbox'

/** Gives up on storage that doesn't answer within 3 seconds. */
export async function boundedStorage<T>(read: Promise<T>): Promise<T> {
  let timer: ReturnType<typeof setTimeout> | undefined
  try {
    return await Promise.race([read, new Promise<T>((_, reject) => { timer = setTimeout(() => reject(new Error('storage read timed out')), 3000) })])
  } finally { clearTimeout(timer) }
}

export class QueueStorage {
  private writes: Promise<unknown> = Promise.resolve()
  private writeErrors = new Set<string>()
  private readError = false
  private conflictErrors = new Set<string>()
  private protectionErrors = new Set<string>()
  private externalErrors = new Set<string>()
  private protectedIds = new Set<string>()
  private failedUnprotectIds = new Set<string>()
  private pendingDeletions = new Map<string, DeletionMarker>()

  private readonly outbox: Outbox
  private readonly tabId: string
  private readonly notify: () => void

  constructor(outbox: Outbox, tabId: string, notify: () => void) {
    this.outbox = outbox
    this.tabId = tabId
    this.notify = notify
  }

  /** Forgets everything about the session that ended. Writes under way go on, in order. */
  reset() {
    this.protectedIds.clear()
    this.failedUnprotectIds.clear()
    this.pendingDeletions.clear()
    this.writeErrors.clear()
    this.conflictErrors.clear()
    this.protectionErrors.clear()
    this.externalErrors.clear()
    this.readError = false
  }

  // ---- what failed ------------------------------------------------------------

  /** Unsaved work is in memory only, or stored work could not be read. */
  get failed() {
    return this.writesFailed || this.readError || this.conflictErrors.size > 0 || this.externalErrors.size > 0
  }

  get writesFailed() {
    return this.writeErrors.size > 0 || this.protectionErrors.size > 0
  }

  /** Stored commands could not be read, or their copies disagree: nothing may be sent. */
  get readFailed() {
    return this.readError
  }

  setReadFailed() {
    this.readError = true
    this.notify()
  }

  setReadWorked() {
    if (!this.readError) return
    this.readError = false
    this.notify()
  }

  setExternalError(key: string, failed: boolean) {
    if (failed) this.externalErrors.add(key)
    else this.externalErrors.delete(key)
    this.notify()
  }

  /** The conflict of this refused edit is not stored: only the command holds the text. */
  conflictUnstored(commandId: string) {
    this.conflictErrors.add(commandId)
  }

  conflictSettled(commandId: string) {
    this.conflictErrors.delete(commandId)
  }

  // ---- writes -----------------------------------------------------------------

  /** The newest write issued; a different promise means more was written since. */
  get lastWrite() {
    return this.writes
  }

  /** Resolves once every write issued so far has finished. */
  idle() {
    return this.writes.then(() => undefined)
  }

  save(e: OutboxEntry) {
    e.generation = (e.generation ?? 0) + 1
    const copy: OutboxEntry = { ...e, state: e.state as EntryState }
    if (this.protectedIds.has(e.commandId)) this.protectEntry(copy)
    this.persist(() => this.outbox.put(copy), e.commandId)
  }

  persist(op: () => Promise<void>, key = 'general') {
    void this.write(op, key)
  }

  // Outbox writes run in issue order, so a delete never overtakes its put.
  // A failed write is surfaced (failed), not swallowed.
  write(op: () => Promise<void>, key = 'general') {
    const next = this.writes.then(op).then(
      () => {
        if (this.writeErrors.delete(key)) this.notify()
      },
      () => {
        this.writeErrors.add(key)
        this.notify()
      },
    )
    this.writes = next
    return next
  }

  /** A write in the same order whose failure needs no warning: a later start does it again. */
  writeQuietly(op: () => Promise<void>) {
    this.writes = this.writes.then(op).catch(() => undefined)
  }

  /** Stores every command again after a failure, with its backup. */
  storeAgain(entries: readonly OutboxEntry[]) {
    for (const id of this.failedUnprotectIds) this.unprotect(id)
    for (const e of entries) {
      if (this.protectedIds.has(e.commandId)) this.protectEntry(e)
      this.save(e)
    }
  }

  // ---- synchronous backups ----------------------------------------------------

  /** From now on every save of this command also writes its backup. */
  protect(commandId: string) {
    this.protectedIds.add(commandId)
  }

  /** Writes the backup now; false when it could not be stored. */
  protectEntry(e: OutboxEntry): boolean {
    try {
      if (!this.outbox.protect) {
        this.protectionErrors.add(e.commandId)
        this.notify()
        return false
      }
      this.outbox.protect(e)
      this.protectionErrors.delete(e.commandId)
      return true
    } catch {
      this.protectionErrors.add(e.commandId)
      this.notify()
      return false
    }
  }

  private unprotect(id: string) {
    this.protectedIds.delete(id)
    try { this.outbox.unprotect?.(id); this.protectionErrors.delete(id); this.failedUnprotectIds.delete(id) } catch {
      this.failedUnprotectIds.add(id)
      this.protectionErrors.add(id)
      this.notify()
    }
  }

  // ---- deletions --------------------------------------------------------------

  /** Deletions that are marked but not yet stored. */
  get deletionsPending() {
    return this.pendingDeletions.size > 0
  }

  /** Marks the command as deleted at once, then deletes its copies in write order. */
  scheduleDeletion(e: OutboxEntry) {
    const marker = { commandId: e.commandId, userId: e.userId, tabId: this.tabId }
    this.pendingDeletions.set(e.commandId, marker)
    try {
      if (!this.outbox.markDeleted) throw new Error('deletion marker unavailable')
      this.outbox.markDeleted(marker)
    } catch {
      this.protectionErrors.add(`delete:${e.commandId}`)
      this.notify()
    }
    this.deleteDurably(marker)
  }

  /** Deletes the copies of a command whose marker is already stored. */
  finishDeletion(marker: DeletionMarker) {
    this.awaitDeletion(marker)
    this.deleteDurably(marker)
  }

  /** Leaves the deletion to the next retryDeletions(). */
  awaitDeletion(marker: DeletionMarker) {
    this.pendingDeletions.set(marker.commandId, marker)
  }

  retryDeletions() {
    for (const marker of this.pendingDeletions.values()) this.deleteDurably(marker)
  }

  private deleteDurably(marker: DeletionMarker) {
    const id = marker.commandId
    const key = `delete:${id}`
    this.persist(async () => {
      // Retry the synchronous marker before touching either durable copy.
      if (!this.outbox.markDeleted) throw new Error('deletion marker unavailable')
      this.outbox.markDeleted(marker)
      this.protectionErrors.delete(key)
      const backup = (this.outbox.accessibleProtected?.() ?? this.outbox.protected?.() ?? []).find((e) => e.commandId === id)
      if (backup && backup.userId !== marker.userId) throw new Error('backup belongs to another user')
      await this.outbox.delete(id)
      this.outbox.unprotect?.(id)
      this.outbox.unmarkDeleted?.(id)
      this.protectedIds.delete(id)
      this.failedUnprotectIds.delete(id)
      this.protectionErrors.delete(id)
      this.writeErrors.delete(id)
      this.pendingDeletions.delete(id)
    }, key)
  }

  // ---- sign-outs --------------------------------------------------------------

  /** The user's last sign-out on the seq scale, 0 if none. An unreadable marker blocks replay in adoption. */
  signOutCutoff(userId: string | undefined) {
    try { return (userId && this.outbox.signOutCutoff?.(userId)) || 0 } catch { return 0 }
  }

  /** Whether the command died with a sign-out, here or in another tab. */
  signedOut(e: OutboxEntry) {
    try { return !!this.outbox.signedOut?.(e) } catch { return false }
  }

  /** The command died with a sign-out, which also removes its copies. */
  forget(commandId: string) {
    this.protectedIds.delete(commandId)
    this.conflictErrors.delete(commandId)
  }
}
