// The one command queue (AD-16). Every write goes through it:
//  - commands run in FIFO order, at most one in flight per target item, and
//    a command naming an item whose create is not yet acknowledged waits;
//  - queued commands with the same coalesce key merge into the newest one
//    (content writes), and send-time preparation adds their base revision;
//  - every command sits in the outbox until acknowledged, so a reload
//    replays it; network failures and 5xx retry with the same commandId;
//  - other rejections go to the command's handler (rollback), except a
//    rejected create, which stays as a failed entry until Retry or Discard.

import { v7 as uuidv7 } from 'uuid'
import { ApiError } from './client'
import type { EntryState, Outbox, OutboxEntry } from './outbox'

export type { OutboxEntry as QueueEntry } from './outbox'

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
  rejected?(e: OutboxEntry, err: ApiError): void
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
  private running = false
  private paused = false
  private lastSeq = 0
  private attempts = new Map<string, number>()
  private timers = new Map<string, ReturnType<typeof setTimeout>>()
  private writes: Promise<unknown> = Promise.resolve()
  private version = 0
  private storageError = false
  private adopter: ReturnType<typeof setInterval> | undefined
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

  // ---- lifecycle --------------------------------------------------------------

  /**
   * Starts (or resumes) sending for userId. The first start loads the
   * outbox: the user's commands replay, anyone else's are deleted.
   */
  async start(userId: string) {
    if (this.userId === userId) {
      this.paused = false
      this.pump()
      return
    }
    if (this.userId !== undefined) this.reset()
    this.userId = userId
    // Commands queued before the user was known are stored again with it.
    for (const e of this.list) {
      e.userId = userId
      this.save(e)
    }
    this.opts.locks?.hold(tabLock(this.opts.tabId))
    try {
      await this.adopt()
    } finally {
      this.markLoaded()
    }
    if (this.userId !== userId) return
    this.running = true
    this.paused = false
    this.adopter ??= setInterval(() => void this.adopt().then(() => this.pump()), this.opts.adoptEvery ?? 15_000)
    // A reloaded tab's previous document can hold its lock a moment longer: look again soon.
    for (const ms of [500, 1500, 4000]) setTimeout(() => this.userId === userId && void this.adopt().then(() => this.pump()), ms)
    this.notify()
    this.pump()
  }

  /**
   * Takes over the stored commands of tabs that are gone (this user's), and
   * deletes another user's once their tab is gone. One tab at a time does
   * this, so a command is adopted once.
   */
  private async adopt() {
    const userId = this.userId
    const run = async () => {
      const stored = await this.opts.outbox.all()
      const alive = this.opts.locks ? new Set(await this.opts.locks.held()) : undefined
      const taken: OutboxEntry[] = []
      for (const e of stored) {
        if (e.tabId === this.opts.tabId || (alive && alive.has(tabLock(e.tabId)))) continue
        if (e.userId !== userId) {
          await this.write(() => this.opts.outbox.delete(e.commandId))
          continue
        }
        if (this.list.some((x) => x.commandId === e.commandId)) continue
        e.tabId = this.opts.tabId
        if (e.state !== 'failed') e.state = 'queued'
        await this.write(() => this.opts.outbox.put(e))
        taken.push(e)
      }
      return taken
    }
    const taken = await (this.opts.locks ? this.opts.locks.exclusive('nucleus-outbox-adopt', run) : run())
    if (this.userId !== userId || !taken.length) return
    // Adopted commands keep their FIFO place among this tab's.
    this.list = [...taken, ...this.list].sort((a, b) => a.seq - b.seq)
    this.lastSeq = Math.max(this.lastSeq, ...this.list.map((e) => e.seq))
    for (const e of taken) this.applyOf(e)
    this.notify()
  }

  /** Stops sending until start() (the session is gone); queued commands are kept. */
  pause() {
    this.paused = true
  }

  /** Sign-out: forgets every queued command, here and in the outbox. */
  async clear() {
    this.reset()
    this.persist(() => this.opts.outbox.clear())
    await this.idle()
    this.notify()
  }

  private reset() {
    clearInterval(this.adopter)
    this.adopter = undefined
    for (const t of this.timers.values()) clearTimeout(t)
    this.timers.clear()
    this.attempts.clear()
    this.list = []
    this.userId = undefined
    this.running = false
    this.paused = false
  }

  /** Resolves once every outbox write issued so far has finished (tests). */
  idle() {
    return this.writes.then(() => undefined)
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
    return this.storageError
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
    if (input.coalesce) {
      const same = this.list.find((e) => e.coalesce === input.coalesce && e.state === 'queued' && !e.sent)
      if (same) {
        same.payload = input.payload
        this.applyOf(same)
        this.save(same)
        this.notify()
        this.pump(!!input.keepalive)
        return same
      }
    }
    this.lastSeq = Math.max(Date.now() * 1000, this.lastSeq + 1)
    const e: OutboxEntry = {
      commandId: uuidv7(),
      seq: this.lastSeq,
      userId: this.userId ?? '',
      tabId: this.opts.tabId,
      orgId: input.orgId,
      name: input.name,
      target: input.target,
      deps: input.deps ?? [],
      coalesce: input.coalesce,
      payload: input.payload,
      baseHint: input.baseHint,
      create: input.create,
      meta: input.meta,
      state: 'queued',
    }
    this.list.push(e)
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

  /** Removes queued, unsent entries matching pred, without running anything. */
  drop(pred: (e: OutboxEntry) => boolean) {
    const gone = this.list.filter((e) => e.state === 'queued' && !e.sent && pred(e))
    if (!gone.length) return gone
    this.list = this.list.filter((e) => !gone.includes(e))
    for (const e of gone) this.persist(() => this.opts.outbox.delete(e.commandId))
    this.notify()
    return gone
  }

  /** Sends a failed command again, under the same commandId. */
  retry(commandId: string) {
    const e = this.list.find((x) => x.commandId === commandId)
    if (!e || e.state !== 'failed') return
    e.state = 'queued'
    e.error = undefined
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
      this.persist(() => this.opts.outbox.delete(x.commandId))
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
    for (let j = 0; j < i; j++) {
      const o = this.list[j]
      if (o.target === e.target || e.deps.includes(o.target)) return true
    }
    return false
  }

  private pump(keepalive = false) {
    if (!this.running || this.paused) return
    for (let i = 0; i < this.list.length; i++) {
      if (this.list[i].state === 'queued' && !this.blocked(i)) this.send(this.list[i], keepalive)
    }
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
      (err: unknown) => {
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
          if (e.create) h?.rejected?.(e, apiErr)
          h?.failed?.(e, apiErr)
          this.notify()
          this.pump()
          return
        }
        if (e.create) {
          e.state = 'failed'
          e.error = { code: apiErr.code, message: apiErr.message, details: apiErr.details }
          this.save(e)
        } else {
          this.remove(e)
        }
        h?.rejected?.(e, apiErr)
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
    this.persist(() => this.opts.outbox.delete(e.commandId))
  }

  private applyOf(e: OutboxEntry) {
    const prev = this.handlers.get(e.name)?.apply?.(e)
    if (e.prev === undefined && prev !== undefined) e.prev = prev
  }

  private save(e: OutboxEntry) {
    const copy: OutboxEntry = { ...e, state: e.state as EntryState }
    this.persist(() => this.opts.outbox.put(copy))
  }

  // Outbox writes run in issue order, so a delete never overtakes its put.
  // A failed write is surfaced (storageFailed), not swallowed.
  private persist(op: () => Promise<void>) {
    void this.write(op)
  }

  private write(op: () => Promise<void>) {
    const next = this.writes.then(op).then(
      () => {
        if (this.storageError) {
          this.storageError = false
          this.notify()
        }
      },
      () => {
        this.storageError = true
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
