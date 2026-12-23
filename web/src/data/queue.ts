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

import { v7 as uuidv7 } from 'uuid'
import { ApiError } from './client'
import type { Conflict, DamagedBackup, DeletionMarker, EntryState, Outbox, OutboxEntry } from './outbox'

export type { OutboxEntry as QueueEntry } from './outbox'
export type DivergentCopies = { backup: OutboxEntry; outbox: OutboxEntry }

function equivalentCopies(a: OutboxEntry, b: OutboxEntry) {
  const transient = a.state !== 'failed' && b.state !== 'failed'
  return JSON.stringify(transient ? { ...a, state: 'queued' } : a) === JSON.stringify(transient ? { ...b, state: 'queued' } : b)
}

/** Sends one command; rejects with ApiError. */
export type Transport = (name: string, payload: Record<string, unknown>, commandId: string, opts: { keepalive: boolean }) => Promise<unknown>

/** What a command name does around the queue. Every hook is optional. */
export interface CommandHandler {
  /** The payload to send, computed once at first send (content writes add their base here). */
  prepare?(e: OutboxEntry): Record<string, unknown>
  /** Applies the optimistic change; idempotent. Returns what it replaced (kept as `prev` on first apply). */
  apply?(e: OutboxEntry): unknown
  /** The server acknowledged the command. */
  acked?(e: OutboxEntry, result: unknown): void
  /** The server refused the command (not a network or 5xx failure). */
  rejected?(e: OutboxEntry, err: ApiError, isCurrent: () => boolean): void | Promise<void>
  /** A failed create, or a command depending on it, was discarded. */
  discarded?(e: OutboxEntry): void
  /** The server kept failing (5xx): the command stays as failed (Retry or Discard). */
  failed?(e: OutboxEntry, err: ApiError): void
}

export interface EnqueueInput {
  orgId: string
  name: string
  target: string
  deps?: string[]
  lane?: string
  coalesce?: string
  payload: Record<string, unknown>
  baseHint?: number
  create?: boolean
  meta?: OutboxEntry['meta']
  /** Send with keepalive (the tab is closing). */
  keepalive?: boolean
}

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

export interface QueueOptions {
  transport: Transport
  outbox: Outbox
  /** This tab: it sends and deletes only its own commands. */
  tabId: string
  /** Tab liveness; without it this tab adopts every stored command (one tab). */
  locks?: TabLocks
  /** Backoff before each retry, in ms; the last value repeats. */
  retryDelays?: number[]
  /** After this many 5xx answers a command fails (Retry or Discard). */
  maxServerRetries?: number
  /** How often to adopt commands of closed tabs, in ms. */
  adoptEvery?: number
}

const DEFAULT_DELAYS = [500, 1000, 2000, 4000, 8000, 10_000]
const tabLock = (id: string) => `nucleus-tab:${id}`

export async function boundedStorage<T>(read: Promise<T>): Promise<T> {
  let timer: ReturnType<typeof setTimeout> | undefined
  try {
    return await Promise.race([read, new Promise<T>((_, reject) => { timer = setTimeout(() => reject(new Error('storage read timed out')), 3000) })])
  } finally { clearTimeout(timer) }
}

/** Network failures and 5xx are retried with the same commandId; anything else is a rejection. */
export function retryable(err: unknown) {
  return !(err instanceof ApiError) || err.status === 0 || err.status >= 500
}

export class CommandQueue {
  private list: OutboxEntry[] = []
  private handlers = new Map<string, CommandHandler>()
  private listeners = new Set<() => void>()
  private ackListeners = new Set<(e: OutboxEntry, result: unknown) => void>()
  private userId: string | undefined
  private session = 0
  private running = false
  private paused = false
  private lastSeq = 0
  private attempts = new Map<string, number>()
  private timers = new Map<string, ReturnType<typeof setTimeout>>()
  private writes: Promise<unknown> = Promise.resolve()
  private version = 0
  private storageErrors = new Set<string>()
  private readError = false
  private conflictErrors = new Set<string>()
  private protectionErrors = new Set<string>()
  private externalErrors = new Set<string>()
  private protectedIds = new Set<string>()
  private failedUnprotectIds = new Set<string>()
  private pendingDeletions = new Map<string, DeletionMarker>()
  private adopter: ReturnType<typeof setInterval> | undefined
  private adoption: Promise<void> | undefined
  private clearing: Promise<unknown> | undefined
  /** Whether the last clear() stored its sign-out marker. */
  signOutMarked = false
  private startRequest = 0
  private rejectionHandlers = new Set<Promise<void>>()
  private conflictWrites: Promise<void> = Promise.resolve()
  private readonly delays: number[]

  private readonly opts: QueueOptions
  private markLoaded!: () => void
  /** Resolves once the first start() has loaded the stored commands. */
  readonly loaded: Promise<void>

  constructor(opts: QueueOptions) {
    this.opts = opts
    this.loaded = new Promise((r) => (this.markLoaded = r))
    this.delays = opts.retryDelays?.length ? opts.retryDelays : DEFAULT_DELAYS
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
   * outbox: the user's commands replay, anyone else's are deleted.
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
    if (this.cutoffOf(userId)) this.writes = this.writes.then(() => this.opts.outbox.clear(userId, true)).catch(() => undefined)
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
      this.save(e)
    }
    this.opts.locks?.hold(tabLock(this.opts.tabId))
    try {
      await boundedStorage(this.adopt())
    } catch {
      if (this.session === session) { this.readError = true; this.notify() }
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
   * Takes over the stored commands of tabs that are gone (this user's), and
   * deletes another user's once their tab is gone. One tab at a time does
   * this, so a command is adopted once.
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
    const run = async () => {
      let stored: OutboxEntry[]
      try {
        stored = await boundedStorage(this.opts.outbox.all())
        if (this.session !== session) return []
        if (this.readError) { this.readError = false; this.notify() }
      } catch {
        if (this.session !== session) return []
        // A backup may be older than an inaccessible IDB copy. Keep both and
        // retry adoption later instead of replaying an uncertain payload.
        this.readError = true
        this.notify()
        return []
      }
      // A tab can close before IndexedDB finishes its last write. Its
      // synchronous backup is newer than the asynchronous copy, if any.
      const byId = new Map(stored.map((e) => [e.commandId, e]))
      const backedUp = new Set<string>()
      try {
        const markers = this.opts.outbox.deleted?.() ?? []
        const alive = this.opts.locks ? new Set(await this.opts.locks.held()) : undefined
        if (this.session !== session) return []
        for (const marker of markers) {
          if (marker.userId !== userId) continue
          const row = byId.get(marker.commandId)
          if (row && row.userId !== userId) continue
          byId.delete(marker.commandId)
          if (marker.tabId === this.opts.tabId || !alive?.has(tabLock(marker.tabId))) {
            this.pendingDeletions.set(marker.commandId, marker)
            this.deleteDurably(marker)
          }
        }
        const deletedIds = new Set(markers.filter((m) => m.userId === userId).map((m) => m.commandId))
        for (const e of this.opts.outbox.protected?.() ?? []) {
          if (deletedIds.has(e.commandId) && e.userId === userId) continue
          const other = byId.get(e.commandId)
          // A colliding foreign copy cannot be overwritten or used to replay.
          if (e.userId !== userId) {
            if (other?.userId === userId) { byId.delete(e.commandId); this.readError = true; this.notify() }
            continue
          }
          if (other && other.userId !== userId) { byId.delete(e.commandId); this.readError = true; this.notify(); continue }
          backedUp.add(e.commandId)
          if (other) {
            const a = e.generation ?? 0, b = other.generation ?? 0
            // An offline retry changes only the in-memory state; the queued
            // backup and IndexedDB copy can therefore have the same revision
            // but say "retrying" and "inflight". Both replay as queued.
            if (a === b && !equivalentCopies(e, other)) {
              // Older versions lacked ordering information. Retain both until
              // they can be reconciled rather than guessing which edit won.
              byId.delete(e.commandId)
              this.readError = true
              this.notify()
              continue
            }
            if (a < b) continue
          }
          byId.set(e.commandId, e)
        }
      } catch {
        if (this.session !== session) return []
        // The unreadable backup could contain a newer version than IDB.
        this.readError = true
        this.notify()
        return []
      }
      const alive = this.opts.locks ? new Set(await this.opts.locks.held()) : undefined
      if (this.session !== session) return []
      const taken: OutboxEntry[] = []
      for (const e of byId.values()) {
        if (this.session !== session) return []
        if (e.tabId === this.opts.tabId || (alive && alive.has(tabLock(e.tabId)))) continue
        if (e.userId !== userId) continue
        if (this.list.some((x) => x.commandId === e.commandId)) continue
        e.tabId = this.opts.tabId
        if (e.state !== 'failed' && e.state !== 'conflict') e.state = 'queued'
        e.generation = (e.generation ?? 0) + 1
        // Keep the backup current if this tab also closes during recovery.
        if (backedUp.has(e.commandId)) {
          this.protectedIds.add(e.commandId)
          this.protectEntry(e)
        }
        await this.write(() => this.opts.outbox.put(e), e.commandId)
        if (this.session !== session) return []
        taken.push(e)
      }
      return taken
    }
    const taken = await (this.opts.locks ? this.opts.locks.exclusive('nucleus-outbox-adopt', run) : run())
    if (this.session !== session || this.userId !== userId || !taken.length) return
    // Adopted commands keep their FIFO place among this tab's.
    this.list = [...taken, ...this.list].sort((a, b) => a.seq - b.seq)
    this.lastSeq = Math.max(this.lastSeq, ...this.list.map((e) => e.seq))
    if (taken.some((e) => e.state === 'failed' && e.error?.code === 'stale_revision')) taken.filter((e) => e.state === 'failed' && e.error?.code === 'stale_revision').forEach((e) => this.conflictErrors.add(e.commandId))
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
        this.opts.outbox.markSignedOut(userId, Math.max(Date.now() * 1000 + 999, this.lastSeq, this.cutoffOf(userId)))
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
      if (marked) this.writes = this.writes.then(write).catch(() => undefined)
      else this.persist(write)
      await this.idle()
      this.notify()
      return marked || cleared
    })()
    this.clearing = clearing
    void clearing.then(() => { if (this.clearing === clearing) this.clearing = undefined })
    return clearing
  }

  /** Permanently stop this tab and invalidate outstanding async callbacks. */
  private restored = false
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
    for (const t of this.timers.values()) clearTimeout(t)
    this.timers.clear()
    this.attempts.clear()
    this.protectedIds.clear()
    this.failedUnprotectIds.clear()
    this.pendingDeletions.clear()
    this.storageErrors.clear()
    this.conflictErrors.clear()
    this.protectionErrors.clear()
    this.externalErrors.clear()
    this.readError = false
    this.list = []
    this.userId = undefined
    this.running = false
    this.paused = false
  }

  /** Resolves once every outbox write issued so far has finished (tests). */
  idle() {
    return this.writes.then(() => undefined)
  }

  /** Recheck at the moment of an explicit reload. Sign-out resets the
   * queue synchronously, before its durable clear can notify subscribers. */
  private get reloadable() {
    return this.running && !this.clearing && !this.list.length && !this.storageFailed && !this.pendingDeletions.size
  }

  /** Run once after adoption, acknowledgements and their durable deletions.
   * A command can arrive and finish while an earlier deletion is still pending. */
  whenDrained(done: (stillDrained: () => boolean) => void) {
    let checking = false, cancelled = false
    const check = async () => {
      if (checking || !this.running || this.list.length || this.storageFailed) return
      checking = true
      while (this.running && !this.list.length && !this.storageFailed) {
        const writes = this.writes, conflicts = this.conflictWrites
        await Promise.allSettled([writes, conflicts, this.adoption, ...this.rejectionHandlers])
        if (cancelled) return
        if (writes !== this.writes || conflicts !== this.conflictWrites || this.adoption || this.rejectionHandlers.size) continue
        if (this.reloadable) {
          stop()
          const version = this.version
          done(() => this.reloadable && version === this.version && writes === this.writes &&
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
    return this.storageErrors.size > 0 || this.readError || this.conflictErrors.size > 0 || this.protectionErrors.size > 0 || this.externalErrors.size > 0
  }

  /** Retry storage access and pending conflict persistence without discarding copies. */
  async retryStorage() {
    const session = this.session
    for (const marker of this.pendingDeletions.values()) this.deleteDurably(marker)
    try { await boundedStorage(this.idle()) } catch {
      if (this.session === session) this.setExternalStorageError('retry-writes', true)
      return
    }
    if (this.session !== session) return
    this.setExternalStorageError('retry-writes', false)
    try { await boundedStorage(this.adopt()) } catch {
      if (this.session === session) { this.readError = true; this.notify() }
      return
    }
    if (this.session !== session) return
    if (this.readError) return
    for (const id of this.failedUnprotectIds) this.unprotect(id)
    for (const e of this.list) {
      if (this.protectedIds.has(e.commandId)) this.protectEntry(e)
      this.save(e)
    }
    try { await boundedStorage(this.idle()) } catch {
      if (this.session === session) this.setExternalStorageError('retry-writes', true)
      return
    }
    if (this.session !== session) return
    if (this.storageErrors.size || this.protectionErrors.size) return
    for (const e of this.list) {
      if (e.state === 'failed' && e.error?.code === 'stale_revision') this.retry(e.commandId)
    }
    this.pump()
    this.notify()
  }

  setExternalStorageError(key: string, failed: boolean) {
    if (failed) this.externalErrors.add(key)
    else this.externalErrors.delete(key)
    this.notify()
  }

  /** Read every accessible copy for the current user without reconciling it. */
  async recoveryCopies(): Promise<({ source: 'backup' | 'outbox' | 'memory'; entry: OutboxEntry } | { source: 'conflict'; entry: Conflict })[]> {
    const userId = this.userId
    if (!userId) return []
    const copies: ({ source: 'backup' | 'outbox' | 'memory'; entry: OutboxEntry } | { source: 'conflict'; entry: Conflict })[] = []
    try {
      for (const entry of (this.opts.outbox.accessibleProtected?.() ?? this.opts.outbox.protected?.() ?? [])) if (entry.userId === userId) copies.push({ source: 'backup', entry })
    } catch { /* The other store can still be recovered. */ }
    for (const entry of this.list) if (entry.userId === userId) copies.push({ source: 'memory', entry: structuredClone(entry) })
    let timer: ReturnType<typeof setTimeout> | undefined
    try {
      const stored = await Promise.race([
        this.opts.outbox.all(),
        new Promise<OutboxEntry[]>((_, reject) => { timer = setTimeout(() => reject(new Error('storage read timed out')), 3000) }),
      ])
      for (const entry of stored) if (entry.userId === userId) copies.push({ source: 'outbox', entry })
    } catch { /* A synchronous backup remains useful even if IndexedDB is blocked. */ }
    finally { clearTimeout(timer) }
    try {
      for (const entry of await boundedStorage(this.opts.outbox.conflicts())) if (entry.userId === userId) copies.push({ source: 'conflict', entry })
    } catch { /* Other accessible copies are still useful. */ }
    return this.userId === userId ? copies : []
  }

  /** Only same-user, inactive-tab pairs may be offered for explicit recovery. */
  async divergentCopies(): Promise<DivergentCopies[]> {
    const userId = this.userId, session = this.session
    if (!userId) return []
    const backups = this.opts.outbox.accessibleProtected?.() ?? this.opts.outbox.protected?.() ?? []
    const rows = await boundedStorage(this.opts.outbox.all())
    const alive = this.opts.locks ? new Set(await boundedStorage(this.opts.locks.held())) : undefined
    if (this.session !== session || this.userId !== userId) return []
    return backups.flatMap((backup) => {
      const row = rows.find((e) => e.commandId === backup.commandId)
      if (!row || backup.userId !== userId || row.userId !== userId ||
          (row.generation ?? 0) !== (backup.generation ?? 0) || equivalentCopies(backup, row) ||
          this.list.some((e) => e.commandId === row.commandId) ||
          alive?.has(tabLock(row.tabId)) || alive?.has(tabLock(backup.tabId))) return []
      return [{ backup, outbox: row }]
    })
  }

  /** After export and confirmation, tombstone both copies so neither can replay. */
  async discardDownloadedDivergent(copies: DivergentCopies[]) {
    const session = this.session
    const discard = async () => {
      const current = await this.divergentCopies()
      if (this.session !== session || !this.opts.outbox.markDeleted) throw new Error('session changed or deletion unavailable')
      for (const pair of copies) {
        if (!current.some((candidate) => JSON.stringify(candidate) === JSON.stringify(pair))) throw new Error('copies changed')
      }
      for (const pair of copies) {
        const marker = { commandId: pair.backup.commandId, userId: pair.backup.userId, tabId: this.opts.tabId }
        this.opts.outbox.markDeleted(marker)
        this.pendingDeletions.set(marker.commandId, marker)
        this.deleteDurably(marker)
      }
    }
    await (this.opts.locks ? this.opts.locks.exclusive('nucleus-outbox-adopt', discard) : discard())
    await this.retryStorage()
  }

  /** Raw damaged backups are exposed only when a durable same-user command proves ownership. */
  async damagedBackups(): Promise<DamagedBackup[]> {
    const userId = this.userId
    if (!userId || !this.opts.outbox.damaged) return []
    const damaged = this.opts.outbox.damaged()
    let timer: ReturnType<typeof setTimeout> | undefined
    let stored: OutboxEntry[]
    try {
      stored = await Promise.race([
        this.opts.outbox.all(),
        new Promise<OutboxEntry[]>((_, reject) => { timer = setTimeout(() => reject(new Error('storage read timed out')), 3000) }),
      ])
    } finally { clearTimeout(timer) }
    if (this.userId !== userId) return []
    const alive = this.opts.locks ? new Set(await this.opts.locks.held()) : undefined
    if (this.userId !== userId) return []
    return damaged.flatMap((b) => {
      const entry = stored.find((e) => e.commandId === b.commandId && e.userId === userId)
      // Never resolve a deletion on behalf of another live tab.
      if (b.kind === 'deletion' && entry && entry.tabId !== this.opts.tabId && alive?.has(tabLock(entry.tabId))) return []
      return entry ? [{ ...b, entry }] : []
    })
  }

  /** Called only after the user downloads and explicitly chooses to remove these bytes. */
  async removeDownloadedDamaged(backups: DamagedBackup[]) {
    const owned = await this.damagedBackups()
    if (!this.opts.outbox.removeDamaged) throw new Error('removal unavailable')
    for (const backup of backups) {
      if (!owned.some((b) => b.commandId === backup.commandId && b.raw === backup.raw && b.kind === backup.kind && JSON.stringify(b.entry) === JSON.stringify(backup.entry))) throw new Error('backup changed or ownership is unavailable')
    }
    for (const backup of backups) {
      if (backup.kind === 'deletion') {
        // A damaged tombstone may represent an acknowledged or discarded
        // command. Never remove it and replay the uncertain command.
        if (!this.opts.outbox.markDeleted || !this.userId) throw new Error('deletion protection unavailable')
        const marker = { commandId: backup.commandId, userId: this.userId, tabId: this.opts.tabId }
        this.opts.outbox.markDeleted(marker)
        this.pendingDeletions.set(marker.commandId, marker)
      } else this.opts.outbox.removeDamaged(backup)
    }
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
      const same = this.list.find((e) => e.coalesce === input.coalesce && e.state === 'queued' && !e.sent)
      if (same) {
        same.payload = input.payload
        if (input.keepalive) this.protectedIds.add(same.commandId)
        this.applyOf(same)
        this.save(same)
        this.notify()
        this.pump(!!input.keepalive)
        return same
      }
    }
    this.lastSeq = this.nextSeq()
    const e: OutboxEntry = {
      commandId: uuidv7(),
      seq: this.lastSeq,
      userId: this.userId ?? '',
      tabId: this.opts.tabId,
      orgId: input.orgId,
      name: input.name,
      target: input.target,
      deps: input.deps ?? [],
      lane: input.lane,
      coalesce: input.coalesce,
      payload: input.payload,
      baseHint: input.baseHint,
      create: input.create,
      meta: input.meta,
      state: 'queued',
    }
    if (this.restored) return e
    this.list.push(e)
    if (input.keepalive) this.protectedIds.add(e.commandId)
    this.applyOf(e)
    this.save(e)
    this.notify()
    this.pump(!!input.keepalive)
    return e
  }

  /** Updates a queued entry (for example its base) and stores it. */
  update(e: OutboxEntry, change: Partial<Pick<OutboxEntry, 'baseHint' | 'payload' | 'prev'>>) {
    Object.assign(e, change)
    this.save(e)
  }

  /** Retain a refused edit as a non-replayable, synchronously protected copy. */
  retainConflict(e: OutboxEntry, err: ApiError, payload: Record<string, unknown>) {
    if (!this.list.includes(e)) return
    e.state = 'conflict'
    e.error = { code: err.code, message: err.message, details: err.details }
    e.payload = payload
    this.protectedIds.add(e.commandId)
    this.save(e)
    this.notify()
  }

  updateConflict(name: string, target: string, payload: Record<string, unknown>) {
    const e = this.list.find((x) => x.name === name && x.target === target && (x.state === 'conflict' || x.error?.code === 'stale_revision'))
    if (!e) return false
    e.payload = payload
    this.save(e)
    this.notify()
    return true
  }

  /** Protect edits to an older persisted conflict which has no queue entry. */
  restoreConflict(input: EnqueueInput, latest: unknown, latestRevision: number) {
    if (!this.userId) return false
    this.lastSeq = this.nextSeq()
    const e: OutboxEntry = {
      commandId: uuidv7(), seq: this.lastSeq, userId: this.userId, tabId: this.opts.tabId,
      orgId: input.orgId, name: input.name, target: input.target, deps: input.deps ?? [],
      payload: input.payload, baseHint: input.baseHint, state: 'conflict',
      error: { code: 'stale_revision', message: 'Conflict restored', details: { content: latest, contentRevision: latestRevision } },
    }
    this.list.push(e)
    this.protectedIds.add(e.commandId)
    this.save(e)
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
    const gone = this.list.filter((e) => e.state === 'queued' && !e.sent && pred(e))
    if (!gone.length) return gone
    this.list = this.list.filter((e) => !gone.includes(e))
    for (const e of gone) {
      this.scheduleDeletion(e)
    }
    this.notify()
    return gone
  }

  /** Sends a failed command again, under the same commandId. */
  retry(commandId: string) {
    const e = this.list.find((x) => x.commandId === commandId)
    if (!e || e.state !== 'failed') return
    e.state = 'queued'
    if (e.error?.code !== 'stale_revision') e.error = undefined
    this.attempts.delete(commandId)
    this.applyOf(e)
    this.save(e)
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
    const ids = new Set([e.target])
    const gone = [e]
    for (const x of this.list) {
      if (x === e || x.state === 'inflight') continue
      if (ids.has(x.target) || x.deps.some((d) => ids.has(d))) {
        gone.push(x)
        if (x.create) ids.add(x.target)
      }
    }
    this.list = this.list.filter((x) => !gone.includes(x))
    for (const x of gone) {
      this.scheduleDeletion(x)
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
      this.protectedIds.add(e.commandId)
      if (!this.protectEntry(e)) protectedAll = false
    }
    return protectedAll
  }

  /** Retries every waiting command now (the browser came back online). */
  retryNow() {
    for (const e of this.list) {
      if (e.state !== 'retrying') continue
      clearTimeout(this.timers.get(e.commandId))
      this.timers.delete(e.commandId)
      e.state = 'queued'
    }
    this.notify()
    this.pump()
  }

  // ---- sending ----------------------------------------------------------------

  private blocked(i: number) {
    const e = this.list[i]
    // Items whose commands wait for the user (failed, conflict), or wait on
    // one that does: those don't hold their lane.
    const stuck = new Set<string>()
    for (let j = 0; j < i; j++) {
      const o = this.list[j]
      if (o.target === e.target || e.deps.includes(o.target)) return true
      if (!e.lane) continue
      if (o.state === 'failed' || o.state === 'conflict' || (o.state === 'queued' && [o.target, ...o.deps].some((id) => stuck.has(id)))) stuck.add(o.target)
      else if (o.lane === e.lane) return true
    }
    return false
  }

  private pump(keepalive = false) {
    if (this.restored || !this.running || this.paused || this.readError) return
    this.dropSignedOut()
    for (let i = 0; i < this.list.length; i++) {
      if (this.list[i].state === 'queued' && !this.blocked(i)) this.send(this.list[i], keepalive)
    }
  }

  /** The user's last sign-out on the seq scale, 0 if none. An unreadable marker blocks replay in adopt(). */
  private cutoffOf(userId: string | undefined) {
    try { return (userId && this.opts.outbox.signOutCutoff?.(userId)) || 0 } catch { return 0 }
  }

  /** Always after the last sign-out, even if the clock was set back since. */
  private nextSeq() {
    return Math.max(Date.now() * 1000, this.lastSeq + 1, this.cutoffOf(this.userId) + 1)
  }

  /** Another tab signed this user out: what was queued before that never goes. */
  private dropSignedOut() {
    const gone = this.list.filter((e) => {
      try { return !!this.opts.outbox.signedOut?.(e) } catch { return false }
    })
    if (!gone.length) return
    this.list = this.list.filter((e) => !gone.includes(e))
    for (const e of gone) {
      clearTimeout(this.timers.get(e.commandId))
      this.timers.delete(e.commandId)
      this.protectedIds.delete(e.commandId)
      this.conflictErrors.delete(e.commandId)
    }
    this.notify()
  }

  private send(e: OutboxEntry, keepalive: boolean) {
    const h = this.handlers.get(e.name)
    e.state = 'inflight'
    if (!e.sent) e.sent = h?.prepare ? h.prepare(e) : e.payload
    // Stored before the request leaves, so a replay resends this payload.
    this.save(e)
    this.notify()
    const userId = this.userId
    this.opts.transport(e.name, e.sent, e.commandId, { keepalive }).then(
      (result) => {
        if (this.userId !== userId || !this.list.includes(e)) return
        this.remove(e)
        h?.acked?.(e, result)
        for (const l of this.ackListeners) l(e, result)
        this.notify()
        this.pump()
      },
      async (err: unknown) => {
        if (this.userId !== userId || !this.list.includes(e)) return
        if (err instanceof ApiError && err.code === 'unauthenticated') {
          // The session is gone: keep the command for when this user is back.
          e.state = 'queued'
          this.paused = true
          this.notify()
          return
        }
        const serverFault = err instanceof ApiError && err.status >= 500
        if (retryable(err) && !(serverFault && (this.attempts.get(e.commandId) ?? 0) + 1 >= (this.opts.maxServerRetries ?? 8))) {
          this.scheduleRetry(e)
          return
        }
        const apiErr = err as ApiError
        if (serverFault) {
          // The server keeps failing: stop, keep it (it blocks only its own
          // target) and offer Retry or Discard.
          e.state = 'failed'
          e.error = { code: apiErr.code, message: apiErr.message, details: apiErr.details }
          this.save(e)
          if (e.create) h?.rejected?.(e, apiErr, () => this.userId === userId && this.list.includes(e))
          h?.failed?.(e, apiErr)
          this.notify()
          this.pump()
          return
        }
        if (e.create) {
          e.state = 'failed'
          e.error = { code: apiErr.code, message: apiErr.message, details: apiErr.details }
          this.save(e)
        } else if (apiErr.code !== 'stale_revision') {
          this.remove(e)
        }
        try {
          const current = () => this.userId === userId && (apiErr.code !== 'stale_revision' || this.list.includes(e))
          const handled = h?.rejected?.(e, apiErr, current)
          if (handled instanceof Promise) {
            this.rejectionHandlers.add(handled)
            try { await handled } finally { this.rejectionHandlers.delete(handled) }
          }
          if (!current()) return
          if (!e.create && apiErr.code === 'stale_revision' && e.state !== 'conflict') this.remove(e)
          if (apiErr.code === 'stale_revision') this.conflictErrors.delete(e.commandId)
        } catch {
          if (this.userId !== userId || !this.list.includes(e)) return
          // A rejected content edit must remain recoverable if writing its
          // conflict record fails. It remains blocked until explicitly retried.
          e.state = 'failed'
          e.error = { code: 'stale_revision', message: 'Could not store the conflicting edit.', details: apiErr.details }
          this.conflictErrors.add(e.commandId)
          this.save(e)
        }
        this.notify()
        this.pump()
      },
    )
  }

  private scheduleRetry(e: OutboxEntry) {
    const n = this.attempts.get(e.commandId) ?? 0
    this.attempts.set(e.commandId, n + 1)
    e.state = 'retrying'
    const delay = this.delays[Math.min(n, this.delays.length - 1)]
    this.timers.set(
      e.commandId,
      setTimeout(() => {
        this.timers.delete(e.commandId)
        if (e.state !== 'retrying' || !this.list.includes(e)) return
        e.state = 'queued'
        this.notify()
        this.pump()
      }, delay),
    )
    this.notify()
  }

  private remove(e: OutboxEntry) {
    this.list = this.list.filter((x) => x !== e)
    this.attempts.delete(e.commandId)
    this.conflictErrors.delete(e.commandId)
    this.scheduleDeletion(e)
  }

  private scheduleDeletion(e: OutboxEntry) {
    const marker = { commandId: e.commandId, userId: e.userId, tabId: this.opts.tabId }
    this.pendingDeletions.set(e.commandId, marker)
    try {
      if (!this.opts.outbox.markDeleted) throw new Error('deletion marker unavailable')
      this.opts.outbox.markDeleted(marker)
    } catch {
      this.protectionErrors.add(`delete:${e.commandId}`)
      this.notify()
    }
    this.deleteDurably(marker)
  }

  private deleteDurably(marker: DeletionMarker) {
    const id = marker.commandId
    const key = `delete:${id}`
    this.persist(async () => {
      // Retry the synchronous marker before touching either durable copy.
      if (!this.opts.outbox.markDeleted) throw new Error('deletion marker unavailable')
      this.opts.outbox.markDeleted(marker)
      this.protectionErrors.delete(key)
      const backup = (this.opts.outbox.accessibleProtected?.() ?? this.opts.outbox.protected?.() ?? []).find((e) => e.commandId === id)
      if (backup && backup.userId !== marker.userId) throw new Error('backup belongs to another user')
      await this.opts.outbox.delete(id)
      this.opts.outbox.unprotect?.(id)
      this.opts.outbox.unmarkDeleted?.(id)
      this.protectedIds.delete(id)
      this.failedUnprotectIds.delete(id)
      this.protectionErrors.delete(id)
      this.storageErrors.delete(id)
      this.pendingDeletions.delete(id)
    }, key)
  }

  private applyOf(e: OutboxEntry) {
    const prev = this.handlers.get(e.name)?.apply?.(e)
    if (e.prev === undefined && prev !== undefined) e.prev = prev
  }

  private save(e: OutboxEntry) {
    e.generation = (e.generation ?? 0) + 1
    const copy: OutboxEntry = { ...e, state: e.state as EntryState }
    if (this.protectedIds.has(e.commandId)) this.protectEntry(copy)
    this.persist(() => this.opts.outbox.put(copy), e.commandId)
  }

  private protectEntry(e: OutboxEntry): boolean {
    try {
      if (!this.opts.outbox.protect) {
        this.protectionErrors.add(e.commandId)
        this.notify()
        return false
      }
      this.opts.outbox.protect(e)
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
    try { this.opts.outbox.unprotect?.(id); this.protectionErrors.delete(id); this.failedUnprotectIds.delete(id) } catch {
      this.failedUnprotectIds.add(id)
      this.protectionErrors.add(id)
      this.notify()
    }
  }

  // Outbox writes run in issue order, so a delete never overtakes its put.
  // A failed write is surfaced (storageFailed), not swallowed.
  private persist(op: () => Promise<void>, key = 'general') {
    void this.write(op, key)
  }

  private write(op: () => Promise<void>, key = 'general') {
    const next = this.writes.then(op).then(
      () => {
        if (this.storageErrors.delete(key)) this.notify()
      },
      () => {
        this.storageErrors.add(key)
        this.notify()
      },
    )
    this.writes = next
    return next
  }

  /** Applies the optimistic changes of every queued command matching pred again (after a refetch or rollback). */
  reapply(pred: (e: OutboxEntry) => boolean) {
    for (const e of this.list) if (pred(e)) this.applyOf(e)
  }
}
