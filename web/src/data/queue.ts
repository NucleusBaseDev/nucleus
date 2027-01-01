// The one command queue (AD-16). Every write goes through it:
//  - commands run in FIFO order, at most one in flight per target item, and
//    a command naming an item whose create is not yet acknowledged waits;
//    commands of one lane (a project's new issues) go one at a time;
//  - queued commands with the same coalesce key merge into the newest one
//    (content writes), and send-time preparation adds their base revision;
//  - every command sits in the outbox until acknowledged, so a reload
//    replays it; network failures and 5xx retry with the same commandId;
//  - other rejections go to the command's handler (rollback), except a
//    rejected create, which stays as a failed entry until Retry or Discard.

// CommandQueue owns the commands and every step between them. What it needs
// from others is in modules of their own: queueEntries (making and ordering
// commands), queueStorage (their stored copies), queueAdoption (commands of
// closed tabs), queueRecovery (exporting unreadable ones), queueRetry (what
// an error means, and when to send again) and tabLocks (which tabs are open).

import type { ApiError } from './client'
import type { DamagedBackup, OutboxEntry } from './outbox'
import { adoptStored } from './queueAdoption'
import { blocked, commandEntry, conflictEntry, errorOf, unsent, unstoredConflict, withDependents } from './queueEntries'
import { damagedBackups, discardDivergent, divergentCopies, recoveryCopies, removeDamaged, type DivergentCopies, type RecoverySource } from './queueRecovery'
import { outcomeOf, RetryTimers } from './queueRetry'
import { boundedStorage, QueueStorage } from './queueStorage'
import type { CommandHandler, EnqueueInput, QueueOptions } from './queueTypes'
import { tabLock } from './tabLocks'

export type { OutboxEntry as QueueEntry } from './outbox'
export type { DivergentCopies } from './queueRecovery'
export { retryable } from './queueRetry'
export { boundedStorage } from './queueStorage'
export type { CommandHandler, EnqueueInput, QueueOptions, Transport } from './queueTypes'
export { webLocks, type TabLocks } from './tabLocks'

export class CommandQueue {
  private list: OutboxEntry[] = []
  private handlers = new Map<string, CommandHandler>()
  private listeners = new Set<() => void>()
  private ackListeners = new Set<(e: OutboxEntry, result: unknown) => void>()
  private refusedListeners = new Set<(e: OutboxEntry, err: ApiError) => void>()
  private userId: string | undefined
  private session = 0
  private running = false
  private paused = false
  private lastSeq = 0
  private version = 0
  private adopter: ReturnType<typeof setInterval> | undefined
  private adoption: Promise<void> | undefined
  private clearing: Promise<unknown> | undefined
  /** Whether the last clear() stored its sign-out marker. */
  signOutMarked = false
  private startRequest = 0
  private rejectionHandlers = new Set<Promise<void>>()
  private conflictWrites: Promise<void> = Promise.resolve()
  private restored = false

  private readonly opts: QueueOptions
  private readonly retries: RetryTimers
  /** The stored copies of the commands, and what could not be stored. */
  private readonly storage: QueueStorage
  private readonly recovery: RecoverySource
  private markLoaded!: () => void
  /** Resolves once the first start() has loaded the stored commands. */
  readonly loaded: Promise<void>

  constructor(opts: QueueOptions) {
    this.opts = opts
    this.loaded = new Promise((r) => (this.markLoaded = r))
    this.retries = new RetryTimers(opts.retryDelays)
    this.storage = new QueueStorage(opts.outbox, opts.tabId, () => this.notify())
    this.recovery = {
      outbox: opts.outbox,
      storage: this.storage,
      locks: opts.locks,
      tabId: opts.tabId,
      userId: () => this.userId,
      session: () => this.session,
      entries: () => this.list,
    }
  }

  register(name: string, h: CommandHandler) {
    this.handlers.set(name, h)
  }

  /** Serialize conflict writes across sessions; a timed-out operation remains a barrier. */
  trackConflictWrite(op: () => Promise<void>) {
    const session = this.session
    const task = this.conflictWrites.then(async () => { if (this.session === session) await op() })
    this.conflictWrites = task.catch(() => undefined)
    const tracked = boundedStorage(task).finally(() => this.rejectionHandlers.delete(tracked))
    this.rejectionHandlers.add(tracked)
    return tracked
  }

  async waitConflictWrites() {
    const session = this.session
    await boundedStorage(this.conflictWrites)
    if (this.session === session) this.setExternalStorageError('conflict-writes', false)
  }

  // ---- lifecycle --------------------------------------------------------------

  /**
   * Starts (or resumes) sending for userId. The first start loads the
   * outbox: the user's commands replay, anyone else's stay stored.
   */
  async start(userId: string) {
    if (this.restored) return
    const request = ++this.startRequest
    if (this.clearing) {
      const barrier = this.clearing, session = this.session
      try { await boundedStorage(barrier) } catch {
        if (session === this.session && request === this.startRequest) {
          this.setExternalStorageError('clearing', true)
          void barrier.then(() => { if (session === this.session && request === this.startRequest) void this.start(userId) })
        }
        return
      }
      if (request !== this.startRequest) return
      this.setExternalStorageError('clearing', false)
    }
    // What an earlier sign-out could not delete then.
    if (this.storage.signOutCutoff(userId)) this.storage.writeQuietly(() => this.opts.outbox.clear(userId, true))
    if (this.userId === userId) {
      this.paused = false
      this.pump()
      return
    }
    if (this.userId !== undefined) this.reset()
    this.userId = userId
    const session = this.session
    // Commands queued before the user was known are stored again with it.
    for (const e of this.list) {
      e.userId = userId
      this.storage.save(e)
    }
    this.opts.locks?.hold(tabLock(this.opts.tabId))
    try {
      await boundedStorage(this.adopt())
    } catch {
      if (this.session === session) this.storage.setReadFailed()
    } finally {
      this.markLoaded()
    }
    if (this.userId !== userId || this.session !== session) return
    this.running = true
    this.paused = false
    this.adopter ??= setInterval(() => void this.adopt().then(() => this.pump()), this.opts.adoptEvery ?? 15_000)
    // A reloaded tab's previous document can hold its lock a moment longer: look again soon.
    for (const ms of [500, 1500, 4000]) setTimeout(() => this.userId === userId && this.session === session && void this.adopt().then(() => this.pump()), ms)
    this.notify()
    this.pump()
  }

  /**
   * Takes over the stored commands of tabs that are gone (this user's). One
   * tab at a time does this, so a command is adopted once.
   */
  private adopt() {
    if (this.adoption) return this.adoption
    const task = this.adoptOnce().finally(() => { if (this.adoption === task) this.adoption = undefined })
    this.adoption = task
    return task
  }

  private async adoptOnce() {
    const userId = this.userId
    const session = this.session
    const taken = await adoptStored({
      outbox: this.opts.outbox,
      storage: this.storage,
      locks: this.opts.locks,
      tabId: this.opts.tabId,
      userId,
      isCurrent: () => this.session === session,
      holds: (commandId) => this.list.some((x) => x.commandId === commandId),
    })
    if (this.session !== session || this.userId !== userId || !taken.length) return
    // Adopted commands keep their FIFO place among this tab's.
    this.list = [...taken, ...this.list].sort((a, b) => a.seq - b.seq)
    this.lastSeq = Math.max(this.lastSeq, ...this.list.map((e) => e.seq))
    for (const e of taken) if (unstoredConflict(e)) this.storage.conflictUnstored(e.commandId)
    for (const e of taken) this.applyOf(e)
    this.notify()
  }

  /** Stops sending until start() (the session is gone); queued commands are kept. */
  pause() {
    this.paused = true
  }

  /** Invalidate asynchronous continuations before loading a different user. */
  async switchSession() {
    this.reset()
    const session = this.session
    try { await boundedStorage(Promise.allSettled([...this.rejectionHandlers])) } catch {
      if (this.session === session) this.setExternalStorageError('conflict-writes', true)
    }
  }

  /**
   * Sign-out: forgets every queued command, here and in the outbox. Resolves
   * false when neither the deletion nor the sign-out marker could be stored,
   * so the commands may replay.
   */
  clear(signingOut?: string) {
    // The caller names the user: start() may not have reached the queue yet.
    const userId = signingOut ?? this.userId
    // Recorded first and outside the durable store, which may refuse the delete.
    this.signOutMarked = false
    if (userId && this.opts.outbox.markSignedOut) {
      try {
        this.opts.outbox.markSignedOut(userId, Math.max(Date.now() * 1000 + 999, this.lastSeq, this.storage.signOutCutoff(userId)))
        this.signOutMarked = true
      } catch { /* The deletion below is then the only protection. */ }
    }
    const marked = this.signOutMarked
    this.reset()
    // Let already-started conflict writes settle before clearing durable
    // storage; their continuations see the reset and cannot schedule work.
    const clearing = (async () => {
      await Promise.allSettled([...this.rejectionHandlers])
      await this.conflictWrites
      let cleared = false
      // With the marker stored, a failed delete is retried at the next start.
      const write = () => this.opts.outbox.clear(userId).then(() => { cleared = true })
      if (marked) this.storage.writeQuietly(write)
      else this.storage.persist(write)
      await this.idle()
      this.notify()
      return marked || cleared
    })()
    this.clearing = clearing
    void clearing.then(() => { if (this.clearing === clearing) this.clearing = undefined })
    return clearing
  }

  /** Permanently stop this tab and invalidate outstanding async callbacks. */
  discardForRestore() {
    this.restored = true
    this.reset()
    this.notify()
  }

  private reset() {
    this.session++
    this.startRequest++
    this.adoption = undefined
    clearInterval(this.adopter)
    this.adopter = undefined
    this.retries.reset()
    this.storage.reset()
    this.list = []
    this.userId = undefined
    this.running = false
    this.paused = false
  }

  /** Resolves once every outbox write issued so far has finished (tests). */
  idle() {
    return this.storage.idle()
  }

  /** Recheck at the moment of an explicit reload. Sign-out resets the
   * queue synchronously, before its durable clear can notify subscribers. */
  private get reloadable() {
    return this.running && !this.clearing && !this.list.length && !this.storageFailed && !this.storage.deletionsPending
  }

  /** Run once after adoption, acknowledgements and their durable deletions.
   * A command can arrive and finish while an earlier deletion is still pending. */
  whenDrained(done: (stillDrained: () => boolean) => void) {
    let checking = false, cancelled = false
    const check = async () => {
      if (checking || !this.running || this.list.length || this.storageFailed) return
      checking = true
      while (this.running && !this.list.length && !this.storageFailed) {
        const writes = this.storage.lastWrite, conflicts = this.conflictWrites
        await Promise.allSettled([writes, conflicts, this.adoption, ...this.rejectionHandlers])
        if (cancelled) return
        if (writes !== this.storage.lastWrite || conflicts !== this.conflictWrites || this.adoption || this.rejectionHandlers.size) continue
        if (this.reloadable) {
          stop()
          const version = this.version
          done(() => this.reloadable && version === this.version && writes === this.storage.lastWrite &&
            conflicts === this.conflictWrites && !this.adoption && !this.rejectionHandlers.size)
          return
        }
        break
      }
      checking = false
    }
    const stop = this.subscribe(() => void check())
    void check()
    return () => { cancelled = true; stop() }
  }

  // ---- reading ----------------------------------------------------------------

  entries(): readonly OutboxEntry[] {
    return this.list
  }

  find(pred: (e: OutboxEntry) => boolean) {
    return this.list.find(pred)
  }

  /** True after an outbox write failed (until one succeeds): unsaved work is in memory only. */
  get storageFailed() {
    return this.storage.failed
  }

  /** Retry storage access and pending conflict persistence without discarding copies. */
  async retryStorage() {
    const session = this.session
    this.storage.retryDeletions()
    try { await boundedStorage(this.idle()) } catch {
      if (this.session === session) this.setExternalStorageError('retry-writes', true)
      return
    }
    if (this.session !== session) return
    this.setExternalStorageError('retry-writes', false)
    try { await boundedStorage(this.adopt()) } catch {
      if (this.session === session) this.storage.setReadFailed()
      return
    }
    if (this.session !== session) return
    if (this.storage.readFailed) return
    this.storage.storeAgain(this.list)
    try { await boundedStorage(this.idle()) } catch {
      if (this.session === session) this.setExternalStorageError('retry-writes', true)
      return
    }
    if (this.session !== session) return
    if (this.storage.writesFailed) return
    for (const e of this.list) {
      if (unstoredConflict(e)) this.retry(e.commandId)
    }
    this.pump()
    this.notify()
  }

  setExternalStorageError(key: string, failed: boolean) {
    this.storage.setExternalError(key, failed)
  }

  /** Read every accessible copy for the current user without reconciling it. */
  recoveryCopies() {
    return recoveryCopies(this.recovery)
  }

  /** Only same-user, inactive-tab pairs may be offered for explicit recovery. */
  divergentCopies() {
    return divergentCopies(this.recovery)
  }

  /** After export and confirmation, tombstone both copies so neither can replay. */
  async discardDownloadedDivergent(copies: DivergentCopies[]) {
    await discardDivergent(this.recovery, copies)
    await this.retryStorage()
  }

  /** Raw damaged backups are exposed only when a durable same-user command proves ownership. */
  damagedBackups() {
    return damagedBackups(this.recovery)
  }

  /** Called only after the user downloads and explicitly chooses to remove these bytes. */
  async removeDownloadedDamaged(backups: DamagedBackup[]) {
    removeDamaged(this.recovery, backups, await this.damagedBackups())
    await this.retryStorage()
  }

  /** True while any command waits on a network or 5xx retry. */
  get offline() {
    return this.list.some((e) => e.state === 'retrying')
  }

  subscribe(fn: () => void) {
    this.listeners.add(fn)
    return () => {
      this.listeners.delete(fn)
    }
  }

  /** Called after every acknowledged command, once its own handler ran (derived reads refresh on it). */
  onAcked(fn: (e: OutboxEntry, result: unknown) => void) {
    this.ackListeners.add(fn)
    return () => {
      this.ackListeners.delete(fn)
    }
  }

  /** Called after the server refused a command (not a create), once its own handler ran. */
  onRefused(fn: (e: OutboxEntry, err: ApiError) => void) {
    this.refusedListeners.add(fn)
    return () => {
      this.refusedListeners.delete(fn)
    }
  }

  /** Changes on every queue change (useSyncExternalStore). */
  snapshot() {
    return this.version
  }

  private notify() {
    this.version++
    for (const l of this.listeners) l()
  }

  // ---- writing ----------------------------------------------------------------

  /**
   * Queues a command and applies its optimistic change. A command whose
   * coalesce key matches a queued, unsent one replaces that one's payload
   * instead; the merged entry is returned.
   */
  enqueue(input: EnqueueInput): OutboxEntry {
    // Nothing new merges into a command that a sign-out elsewhere dropped.
    this.dropSignedOut()
    if (input.coalesce) {
      const same = this.list.find((e) => e.coalesce === input.coalesce && unsent(e))
      if (same) {
        same.payload = input.payload
        if (input.keepalive) this.storage.protect(same.commandId)
        this.applyOf(same)
        this.storage.save(same)
        this.notify()
        this.pump(!!input.keepalive)
        return same
      }
    }
    this.lastSeq = this.nextSeq()
    const e = commandEntry(input, { seq: this.lastSeq, userId: this.userId ?? '', tabId: this.opts.tabId })
    if (this.restored) return e
    this.list.push(e)
    if (input.keepalive) this.storage.protect(e.commandId)
    this.applyOf(e)
    this.storage.save(e)
    this.notify()
    this.pump(!!input.keepalive)
    return e
  }

  /** Updates a queued entry (for example its base) and stores it. */
  update(e: OutboxEntry, change: Partial<Pick<OutboxEntry, 'baseHint' | 'payload' | 'prev'>>) {
    Object.assign(e, change)
    this.storage.save(e)
  }

  /** Retain a refused edit as a non-replayable, synchronously protected copy. */
  retainConflict(e: OutboxEntry, err: ApiError, payload: Record<string, unknown>) {
    if (!this.list.includes(e)) return
    e.state = 'conflict'
    e.error = errorOf(err)
    e.payload = payload
    this.storage.protect(e.commandId)
    this.storage.save(e)
    this.notify()
  }

  updateConflict(name: string, target: string, payload: Record<string, unknown>) {
    const e = this.list.find((x) => x.name === name && x.target === target && (x.state === 'conflict' || x.error?.code === 'stale_revision'))
    if (!e) return false
    e.payload = payload
    this.storage.save(e)
    this.notify()
    return true
  }

  /** Protect edits to an older persisted conflict which has no queue entry. */
  restoreConflict(input: EnqueueInput, latest: unknown, latestRevision: number) {
    if (!this.userId) return false
    this.lastSeq = this.nextSeq()
    const e = conflictEntry(input, { seq: this.lastSeq, userId: this.userId, tabId: this.opts.tabId }, latest, latestRevision)
    this.list.push(e)
    this.storage.protect(e.commandId)
    this.storage.save(e)
    this.notify()
    return true
  }

  resolveConflict(name: string, target: string) {
    for (const e of [...this.list]) if (e.name === name && e.target === target && e.state === 'conflict') this.remove(e)
    this.notify()
    this.pump()
  }

  /** Removes queued, unsent entries matching pred, without running anything. */
  drop(pred: (e: OutboxEntry) => boolean) {
    const gone = this.list.filter((e) => unsent(e) && pred(e))
    if (!gone.length) return gone
    this.list = this.list.filter((e) => !gone.includes(e))
    for (const e of gone) this.storage.scheduleDeletion(e)
    this.notify()
    return gone
  }

  /**
   * Drops the commands that only made sense after the refused one (meta.follows), and those after them.
   * Each puts back what it changed; what still waits then rolls back to that, too.
   */
  dropFollowing(refused: OutboxEntry) {
    for (const gone of this.drop((x) => x.meta?.follows === refused.commandId)) this.putBack(gone)
  }

  private putBack(gone: OutboxEntry) {
    for (const x of this.list) if (x.name === gone.name && x.target === gone.target) this.update(x, { prev: gone.prev })
    this.handlers.get(gone.name)?.discarded?.(gone)
    this.dropFollowing(gone)
  }

  /** Takes back a failed change of a field, with what followed it. Other changes of the item that waited behind it go on. */
  giveUp(commandId: string) {
    const e = this.list.find((x) => x.commandId === commandId)
    if (!e || e.state !== 'failed') return
    this.list = this.list.filter((x) => x !== e)
    this.storage.scheduleDeletion(e)
    this.putBack(e)
    this.notify()
    this.pump()
  }

  /** Sends a failed command again, under the same commandId. */
  retry(commandId: string) {
    const e = this.list.find((x) => x.commandId === commandId)
    if (!e || e.state !== 'failed') return
    e.state = 'queued'
    if (e.error?.code !== 'stale_revision') e.error = undefined
    this.retries.forgetFailures(commandId)
    this.applyOf(e)
    this.storage.save(e)
    this.notify()
    this.pump()
  }

  /**
   * Sends a failed create again with a changed payload. The commandId is
   * kept: a refused command stores no result, so nothing replays.
   */
  resend(commandId: string, payload: Record<string, unknown>, meta?: OutboxEntry['meta']) {
    const e = this.list.find((x) => x.commandId === commandId)
    if (!e || e.state !== 'failed') return
    e.payload = payload
    e.sent = undefined
    if (meta) e.meta = meta
    this.retry(commandId)
  }

  /**
   * Discards a failed create and every queued command that depends on what
   * it creates (transitively). Each gets its handler's discarded().
   */
  discard(commandId: string) {
    const e = this.list.find((x) => x.commandId === commandId)
    if (!e || e.state !== 'failed') return []
    const gone = withDependents(this.list, e)
    this.list = this.list.filter((x) => !gone.includes(x))
    for (const x of gone) {
      this.storage.scheduleDeletion(x)
      this.handlers.get(x.name)?.discarded?.(x)
    }
    this.notify()
    this.pump()
    return gone
  }

  /** Sends whatever can go now; keepalive lets requests outlive a closing tab. */
  flush(opts: { keepalive?: boolean } = {}) {
    this.pump(!!opts.keepalive)
  }

  /** Back up outstanding edits synchronously before their tab is hidden. */
  protectTarget(target: string): boolean {
    let protectedAll = true
    // Every outstanding command in this tab may contain an edit from a
    // previously visited item, including commands on which others depend.
    void target
    for (const e of this.list) {
      this.storage.protect(e.commandId)
      if (!this.storage.protectEntry(e)) protectedAll = false
    }
    return protectedAll
  }

  /** Retries every waiting command now (the browser came back online). */
  retryNow() {
    for (const e of this.list) {
      if (e.state !== 'retrying') continue
      this.retries.cancel(e.commandId)
      e.state = 'queued'
    }
    this.notify()
    this.pump()
  }

  // ---- sending ----------------------------------------------------------------

  private pump(keepalive = false) {
    if (this.restored || !this.running || this.paused || this.storage.readFailed) return
    this.dropSignedOut()
    for (let i = 0; i < this.list.length; i++) {
      if (this.list[i].state === 'queued' && !blocked(this.list, i)) this.send(this.list[i], keepalive)
    }
  }

  /** Always after the last sign-out, even if the clock was set back since. */
  private nextSeq() {
    return Math.max(Date.now() * 1000, this.lastSeq + 1, this.storage.signOutCutoff(this.userId) + 1)
  }

  /** Another tab signed this user out: what was queued before that never goes. */
  private dropSignedOut() {
    const gone = this.list.filter((e) => this.storage.signedOut(e))
    if (!gone.length) return
    this.list = this.list.filter((e) => !gone.includes(e))
    for (const e of gone) {
      this.retries.cancel(e.commandId)
      this.storage.forget(e.commandId)
    }
    this.notify()
  }

  private send(e: OutboxEntry, keepalive: boolean) {
    const h = this.handlers.get(e.name)
    e.state = 'inflight'
    if (!e.sent) e.sent = h?.prepare ? h.prepare(e) : e.payload
    // Stored before the request leaves, so a replay resends this payload.
    this.storage.save(e)
    this.notify()
    const isCurrent = this.watch(e)
    this.opts.transport(e.name, e.sent, e.commandId, { keepalive }).then(
      (result) => { if (isCurrent()) this.acknowledged(e, h, result) },
      (err: unknown) => (isCurrent() ? this.unanswered(e, h, err) : undefined),
    )
  }

  /** Whether the command is still this queue's: the same user is signed in, and it was not removed. */
  private watch(e: OutboxEntry) {
    const userId = this.userId
    return () => this.userId === userId && this.list.includes(e)
  }

  private acknowledged(e: OutboxEntry, h: CommandHandler | undefined, result: unknown) {
    this.remove(e)
    h?.acked?.(e, result)
    for (const l of this.ackListeners) l(e, result)
    this.notify()
    this.pump()
  }

  /** The send failed, or the server said no. */
  private unanswered(e: OutboxEntry, h: CommandHandler | undefined, err: unknown): void | Promise<void> {
    switch (outcomeOf(err, this.retries.failures(e.commandId), this.opts.maxServerRetries)) {
      case 'signedOut':
        // The session is gone: keep the command for when this user is back.
        e.state = 'queued'
        this.paused = true
        this.notify()
        return
      case 'retry':
        return this.scheduleRetry(e)
      case 'failed':
        // An undo offers no Retry: it is given up, and what it changed goes back.
        return e.meta?.undo ? this.refused(e, h, err as ApiError) : this.serverFailed(e, h, err as ApiError)
      case 'refused':
        return this.refused(e, h, err as ApiError)
    }
  }

  /** The server keeps failing: stop, keep the command (it blocks only its own target) and offer Retry or Discard. */
  private serverFailed(e: OutboxEntry, h: CommandHandler | undefined, err: ApiError) {
    e.state = 'failed'
    e.error = errorOf(err)
    // Its undo waits behind it: nobody wants the change any more, and it would hold the undo up for good.
    if (!e.create && this.list.some((x) => x.meta?.undo && x.name === e.name && x.target === e.target)) return this.giveUp(e.commandId)
    const isCurrent = this.watch(e)
    this.storage.save(e)
    if (e.create) void h?.rejected?.(e, err, isCurrent)
    h?.failed?.(e, err)
    this.notify()
    this.pump()
  }

  /** The server refused the command: a create stays as failed, a stale edit until its conflict is stored, anything else goes. */
  private async refused(e: OutboxEntry, h: CommandHandler | undefined, err: ApiError) {
    const userId = this.userId
    const stale = err.code === 'stale_revision'
    if (e.create) {
      e.state = 'failed'
      e.error = errorOf(err)
      this.storage.save(e)
    } else if (!stale) {
      this.remove(e)
    }
    try {
      const current = () => this.userId === userId && (!stale || this.list.includes(e))
      const handled = h?.rejected?.(e, err, current)
      if (handled instanceof Promise) {
        this.rejectionHandlers.add(handled)
        try { await handled } finally { this.rejectionHandlers.delete(handled) }
      }
      if (!current()) return
      if (!e.create && stale && e.state !== 'conflict') this.remove(e)
      if (stale) this.storage.conflictSettled(e.commandId)
      else if (!e.create) for (const l of this.refusedListeners) l(e, err)
    } catch {
      if (this.userId !== userId || !this.list.includes(e)) return
      // A rejected content edit must remain recoverable if writing its
      // conflict record fails. It remains blocked until explicitly retried.
      e.state = 'failed'
      e.error = { code: 'stale_revision', message: 'Could not store the conflicting edit.', details: err.details }
      this.storage.conflictUnstored(e.commandId)
      this.storage.save(e)
    }
    this.notify()
    this.pump()
  }

  private scheduleRetry(e: OutboxEntry) {
    e.state = 'retrying'
    this.retries.schedule(e.commandId, () => {
      if (e.state !== 'retrying' || !this.list.includes(e)) return
      e.state = 'queued'
      this.notify()
      this.pump()
    })
    this.notify()
  }

  private remove(e: OutboxEntry) {
    this.list = this.list.filter((x) => x !== e)
    this.retries.forgetFailures(e.commandId)
    this.storage.conflictSettled(e.commandId)
    this.storage.scheduleDeletion(e)
  }

  private applyOf(e: OutboxEntry) {
    const prev = this.handlers.get(e.name)?.apply?.(e)
    if (e.prev === undefined && prev !== undefined) e.prev = prev
  }

  /** Applies the optimistic changes of every queued command matching pred again (after a refetch or rollback). */
  reapply(pred: (e: OutboxEntry) => boolean) {
    for (const e of this.list) if (pred(e)) this.applyOf(e)
  }
}
