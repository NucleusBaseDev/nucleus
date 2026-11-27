// The command outbox (AD-16): every queued command is kept in IndexedDB
// until the server acknowledges it, so a closed tab or a reload loses no
// write. IndexedDB also keeps
// stale page edits until the user resolves them.

import { openDB, type IDBPDatabase } from 'idb'
import type { ErrorCode } from './client'

export type EntryState = 'queued' | 'inflight' | 'retrying' | 'failed'

/** One command waiting for the server. Plain JSON, so it can be stored. */
export interface OutboxEntry {
  commandId: string
  /** FIFO position; increases across sessions. */
  seq: number
  /** The signed-in user who queued it: only that user's commands replay. */
  userId: string
  /** The tab that owns it: only that tab sends or deletes it, until another adopts it. */
  tabId: string
  orgId: string
  name: string
  /** The item the command changes: at most one command per target is in flight. */
  target: string
  /** Items whose unacknowledged commands (creates) must be acknowledged first. */
  deps: string[]
  /** Pending commands with the same key are merged into the newest (content writes). */
  coalesce?: string
  /** The payload before send-time preparation. */
  payload: Record<string, unknown>
  /** The payload as first sent; retries resend exactly this, under the same commandId. */
  sent?: Record<string, unknown>
  /** For content writes: the content_revision the tree is based on. */
  baseHint?: number
  /** A create: a rejection keeps it as a failed row offering Retry or Discard. */
  create?: boolean
  state: EntryState
  /** Client-only notes about the command (never sent). */
  meta?: { autoName?: boolean; renames?: number }
  /** The rows it replaced optimistically, for rollback. */
  prev?: unknown
  error?: { code: ErrorCode; message: string; details?: Record<string, unknown> }
}

/** A content write refused as stale, kept until the user resolves it (Reload or Copy my text). */
export interface Conflict {
  pageId: string
  orgId: string
  userId: string
  latest: unknown
  latestRevision: number
  local: unknown
  /** Once KeepAsVersion is acknowledged: the version the edits were kept as, shown until dismissed. */
  kept?: number
}

export interface Outbox {
  all(): Promise<OutboxEntry[]>
  put(e: OutboxEntry): Promise<void>
  delete(commandId: string): Promise<void>
  /** Clears the commands and the conflicts. */
  clear(): Promise<void>
  conflicts(): Promise<Conflict[]>
  putConflict(c: Conflict): Promise<void>
  deleteConflict(pageId: string): Promise<void>
}

/** An outbox in memory (tests, and browsers without IndexedDB). */
export class MemoryOutbox implements Outbox {
  readonly rows = new Map<string, OutboxEntry>()
  readonly conflictRows = new Map<string, Conflict>()
  async conflicts() {
    return [...this.conflictRows.values()].map((c) => structuredClone(c))
  }
  async putConflict(c: Conflict) {
    this.conflictRows.set(c.pageId, structuredClone(c))
  }
  async deleteConflict(pageId: string) {
    this.conflictRows.delete(pageId)
  }
  async all() {
    return [...this.rows.values()].map((e) => structuredClone(e)).sort((a, b) => a.seq - b.seq)
  }
  async put(e: OutboxEntry) {
    this.rows.set(e.commandId, structuredClone(e))
  }
  async delete(commandId: string) {
    this.rows.delete(commandId)
  }
  async clear() {
    this.rows.clear()
    this.conflictRows.clear()
  }
}

const DB = 'nucleus'
const STORE = 'outbox'
const CONFLICTS = 'conflicts'

/** The IndexedDB outbox; falls back to memory where IndexedDB is unavailable. */
export function idbOutbox(): Outbox {
  if (typeof indexedDB === 'undefined') return new MemoryOutbox()
  let db: Promise<IDBPDatabase> | undefined
  const open = () =>
    (db ??= openDB(DB, 2, {
      upgrade(d, from) {
        if (from < 1) d.createObjectStore(STORE, { keyPath: 'commandId' })
        if (from < 2) d.createObjectStore(CONFLICTS, { keyPath: 'pageId' })
      },
    }))
  return {
    async all() {
      const rows = (await (await open()).getAll(STORE)) as OutboxEntry[]
      return rows.sort((a, b) => a.seq - b.seq)
    },
    async put(e) {
      await (await open()).put(STORE, e)
    },
    async delete(commandId) {
      await (await open()).delete(STORE, commandId)
    },
    async clear() {
      const d = await open()
      await d.clear(STORE)
      await d.clear(CONFLICTS)
    },
    async conflicts() {
      return (await (await open()).getAll(CONFLICTS)) as Conflict[]
    },
    async putConflict(c) {
      await (await open()).put(CONFLICTS, c)
    },
    async deleteConflict(pageId) {
      await (await open()).delete(CONFLICTS, pageId)
    },
  }
}
