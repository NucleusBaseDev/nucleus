// The command outbox (AD-16): every queued command is kept in IndexedDB
// until the server acknowledges it, so a closed tab or a reload loses no
// write. IndexedDB also keeps
// stale page edits until the user resolves them.

import { openDB, type IDBPDatabase } from 'idb'
import type { ErrorCode } from './client'
import { allowLegacyEdits, canWrite, dataEpoch } from './epoch'

export type EntryState = 'queued' | 'inflight' | 'retrying' | 'failed' | 'conflict'

/** One command waiting for the server. Plain JSON, so it can be stored. */
export interface OutboxEntry {
  commandId: string
  /** FIFO position; increases across sessions. */
  seq: number
  /** Monotonic version of this command copy, used to reconcile durable stores. */
  generation?: number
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
  meta?: { autoName?: boolean; renames?: number; todayDate?: string; todayWorkspaceId?: string }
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
  /** Original revision of the local tree, absent in older saved conflicts. */
  baseRevision?: number
  local: unknown
  /** Once KeepAsVersion is acknowledged: the version the edits were kept as, shown until dismissed. */
  kept?: number
}

export interface DeletionMarker { commandId: string; userId: string; tabId: string }
export interface DamagedBackup { commandId: string; raw: string; kind?: 'backup' | 'deletion'; entry?: OutboxEntry }

function validEntry(value: unknown): value is OutboxEntry {
  if (!value || typeof value !== 'object' || Array.isArray(value)) return false
  const e = value as OutboxEntry
  const nonempty = (v: unknown) => typeof v === 'string' && v.length > 0
  const record = (v: unknown) => !!v && typeof v === 'object' && !Array.isArray(v)
  return nonempty(e.commandId) && nonempty(e.userId) && nonempty(e.tabId) && nonempty(e.orgId) &&
    nonempty(e.name) && nonempty(e.target) && Number.isSafeInteger(e.seq) && e.seq >= 0 &&
    (e.generation === undefined || Number.isSafeInteger(e.generation) && e.generation >= 0) &&
    Array.isArray(e.deps) && e.deps.every(nonempty) && record(e.payload) &&
    (e.sent === undefined || record(e.sent)) && (e.coalesce === undefined || nonempty(e.coalesce)) &&
    (e.baseHint === undefined || Number.isSafeInteger(e.baseHint) && e.baseHint >= 0) &&
    (e.create === undefined || typeof e.create === 'boolean') &&
    (e.meta === undefined || record(e.meta)) &&
    (e.error === undefined || record(e.error) && nonempty(e.error.code) && typeof e.error.message === 'string') &&
    ['queued', 'inflight', 'retrying', 'failed', 'conflict'].includes(e.state)
}

function validMarker(value: unknown, id: string): value is DeletionMarker {
  if (!value || typeof value !== 'object') return false
  const m = value as DeletionMarker
  return m.commandId === id && typeof m.userId === 'string' && !!m.userId && typeof m.tabId === 'string' && !!m.tabId
}

function validConflict(value: unknown): value is Conflict {
  if (!value || typeof value !== 'object' || Array.isArray(value)) return false
  const c = value as Conflict
  return typeof c.pageId === 'string' && !!c.pageId && typeof c.orgId === 'string' && !!c.orgId &&
    typeof c.userId === 'string' && !!c.userId && Number.isSafeInteger(c.latestRevision) && c.latestRevision >= 0 &&
    'latest' in c && 'local' in c
}

export interface Outbox {
  discardEpoch?(epoch: string): Promise<void>
  all(): Promise<OutboxEntry[]>
  put(e: OutboxEntry): Promise<void>
  delete(commandId: string): Promise<void>
  /** Clears only this user's commands and conflicts, preserving unknown ownership. */
  clear(userId?: string): Promise<void>
  conflicts(): Promise<Conflict[]>
  putConflict(c: Conflict): Promise<void>
  deleteConflict(pageId: string): Promise<void>
  /** Synchronous close-time backup, kept until the command is acknowledged. */
  protect?(entry: OutboxEntry): void
  protected?(): OutboxEntry[]
  /** Accessible entries even when another backup is malformed. */
  accessibleProtected?(): OutboxEntry[]
  unprotect?(commandId: string): void
  markDeleted?(marker: DeletionMarker): void
  deleted?(): DeletionMarker[]
  unmarkDeleted?(commandId: string): void
  damaged?(): DamagedBackup[]
  removeDamaged?(backup: DamagedBackup): void
}

/** An outbox in memory (tests, and browsers without IndexedDB). */
export class MemoryOutbox implements Outbox {
  readonly rows = new Map<string, OutboxEntry>()
  readonly conflictRows = new Map<string, Conflict>()
  readonly protectedRows = new Map<string, OutboxEntry>()
  readonly deletionRows = new Map<string, DeletionMarker>()
  markDeleted(marker: DeletionMarker) { this.deletionRows.set(marker.commandId, structuredClone(marker)) }
  deleted() { return [...this.deletionRows.values()].map((m) => structuredClone(m)) }
  unmarkDeleted(id: string) { this.deletionRows.delete(id) }
  protect(e: OutboxEntry) { this.protectedRows.set(e.commandId, structuredClone(e)) }
  protected() { return [...this.protectedRows.values()].map((e) => structuredClone(e)) }
  unprotect(id: string) { this.protectedRows.delete(id) }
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
  async clear(userId?: string) {
    if (!userId) return
    for (const [id, e] of this.rows) if (e.userId === userId) this.rows.delete(id)
    for (const [id, c] of this.conflictRows) if (c.userId === userId) this.conflictRows.delete(id)
    for (const [id, e] of this.protectedRows) if (e.userId === userId) this.protectedRows.delete(id)
    for (const [id, m] of this.deletionRows) if (m.userId === userId) this.deletionRows.delete(id)
  }
}

const DB = 'nucleus'
const STORE = 'outbox'
const CONFLICTS = 'conflicts'
const CLOSE_BACKUP = 'nucleus:close-backup:'
const DELETION = 'nucleus:deleted-command:'

// A delayed cleanup for A must never delete rows from a later restore C.
// Untagged legacy rows predate the first epoch-aware client.
function expired(value: unknown, outgoing: string) {
  const stamp = (value as { dataEpoch?: string } | null)?.dataEpoch
  return stamp === undefined || stamp === outgoing
}

function belongsTo(value: unknown) {
  const epoch = dataEpoch()
  const stamp = (value as { dataEpoch?: string } | null)?.dataEpoch
  return !epoch || stamp === epoch || (stamp === undefined && allowLegacyEdits())
}

function stamp<T>(value: T) {
  return { ...value, dataEpoch: dataEpoch() }
}

function discardBackups(epoch: string) {
  for (let i = localStorage.length - 1; i >= 0; i--) {
    const key = localStorage.key(i)
    if (!key?.startsWith(CLOSE_BACKUP) && !key?.startsWith(DELETION)) continue
    try { if (!expired(JSON.parse(localStorage.getItem(key) ?? ''), epoch)) continue } catch { /* Old malformed backup. */ }
    localStorage.removeItem(key)
  }
}

/** The IndexedDB outbox; falls back to memory where IndexedDB is unavailable. */
export function idbOutbox(): Outbox {
  const backup = {
    markDeleted(marker: DeletionMarker) { if (canWrite()) localStorage.setItem(DELETION + marker.commandId, JSON.stringify(stamp(marker))) },
    deleted() {
      const markers: DeletionMarker[] = []
      for (let i = 0; i < localStorage.length; i++) {
        const key = localStorage.key(i)
        if (!key?.startsWith(DELETION)) continue
        const marker = JSON.parse(localStorage.getItem(key) ?? '') as DeletionMarker
        if (!validMarker(marker, key.slice(DELETION.length))) throw new Error('deletion marker could not be read')
        if (belongsTo(marker)) markers.push(marker)
      }
      return markers
    },
    unmarkDeleted(id: string) { localStorage.removeItem(DELETION + id) },
    damaged() {
      const damaged: DamagedBackup[] = []
      for (let i = 0; i < localStorage.length; i++) {
        const key = localStorage.key(i)
        if (!key?.startsWith(CLOSE_BACKUP) && !key?.startsWith(DELETION)) continue
        const deletion = key.startsWith(DELETION)
        const prefix = deletion ? DELETION : CLOSE_BACKUP
        const raw = localStorage.getItem(key) ?? ''
        try {
          const value: unknown = JSON.parse(raw)
          if (deletion ? validMarker(value, key.slice(prefix.length)) : validEntry(value) && key === prefix + value.commandId) continue
        } catch { /* Preserve the raw bytes for a verified owner. */ }
        damaged.push({ commandId: key.slice(prefix.length), raw, kind: deletion ? 'deletion' : 'backup' })
      }
      return damaged
    },
    removeDamaged(backup: DamagedBackup) {
      const key = (backup.kind === 'deletion' ? DELETION : CLOSE_BACKUP) + backup.commandId
      if (localStorage.getItem(key) !== backup.raw) throw new Error('backup changed')
      localStorage.removeItem(key)
    },
    protect(e: OutboxEntry) { if (canWrite()) localStorage.setItem(CLOSE_BACKUP + e.commandId, JSON.stringify(stamp(e))) },
    accessibleProtected() {
      const entries: OutboxEntry[] = []
      for (let i = 0; i < localStorage.length; i++) {
        const key = localStorage.key(i)
        if (!key?.startsWith(CLOSE_BACKUP)) continue
        try {
          const e: unknown = JSON.parse(localStorage.getItem(key) ?? '')
          if (!validEntry(e) || key !== CLOSE_BACKUP + e.commandId) continue
          if (belongsTo(e)) entries.push(e)
        } catch { /* Keep malformed entries and export the readable ones. */ }
      }
      return entries
    },
    protected() {
      const entries = this.accessibleProtected()
      let count = 0
      for (let i = 0; i < localStorage.length; i++) {
        const key = localStorage.key(i)
        if (!key?.startsWith(CLOSE_BACKUP)) continue
        try {
          if (!belongsTo(JSON.parse(localStorage.getItem(key) ?? ''))) continue
        } catch { /* Count damaged entries to block uncertain replay. */ }
        count++
      }
      if (count !== entries.length) throw new Error('close backup could not be read')
      return entries
    },
    unprotect(id: string) { localStorage.removeItem(CLOSE_BACKUP + id) },
  }
  if (typeof indexedDB === 'undefined') {
    const memory = new MemoryOutbox()
    // The unavailable durable store might hold a newer copy: do not replay.
    memory.all = async () => { throw new Error('IndexedDB unavailable') }
    memory.conflicts = async () => { throw new Error('IndexedDB unavailable') }
    return Object.assign(memory, backup, { async discardEpoch(epoch: string) { discardBackups(epoch) } })
  }
  let db: Promise<IDBPDatabase> | undefined
  const open = () => {
    if (db) return db
    // A blocked upgrade or broken storage provider may never settle. Report
    // that condition and permit retry; close a late connection if it arrives.
    const attempt = new Promise<IDBPDatabase>((resolve, reject) => {
      let timedOut = false
      const timer = setTimeout(() => { timedOut = true; reject(new Error('IndexedDB open timed out')) }, 3000)
      openDB(DB, 2, {
        upgrade(d, from) {
          if (from < 1) d.createObjectStore(STORE, { keyPath: 'commandId' })
          if (from < 2) d.createObjectStore(CONFLICTS, { keyPath: 'pageId' })
        },
      }).then((opened) => {
        clearTimeout(timer)
        if (timedOut) opened.close()
        else resolve(opened)
      }, (err: unknown) => { clearTimeout(timer); reject(err) })
    })
    const wrapped = attempt.catch((err: unknown) => {
      if (db === wrapped) db = undefined
      throw err
    })
    db = wrapped
    return wrapped
  }
  return {
    ...backup,
    async discardEpoch(epoch) {
      try { discardBackups(epoch) } finally {
        const tx = (await open()).transaction([STORE, CONFLICTS], 'readwrite')
        for (const name of [STORE, CONFLICTS]) {
          let cursor = await tx.objectStore(name).openCursor()
          while (cursor) {
            if (expired(cursor.value, epoch)) await cursor.delete()
            cursor = await cursor.continue()
          }
        }
        await tx.done
      }
    },
    async all() {
      const rows = (await (await open()).getAll(STORE)) as OutboxEntry[]
      return rows.filter((row) => belongsTo(row)).sort((a, b) => a.seq - b.seq)
    },
    async put(e) {
      const d = await open()
      if (canWrite()) await d.put(STORE, stamp(e))
    },
    async delete(commandId) {
      const d = await open()
      if (canWrite()) await d.delete(STORE, commandId)
    },
    async clear(userId) {
      if (!userId) return
      const d = await open()
      if (!canWrite()) return
      const tx = d.transaction([STORE, CONFLICTS], 'readwrite')
      for (const name of [STORE, CONFLICTS]) {
        const store = tx.objectStore(name)
        let cursor = await store.openCursor()
        while (cursor) {
          const value: unknown = cursor.value
          if (name === STORE ? validEntry(value) && value.userId === userId : validConflict(value) && value.userId === userId) await cursor.delete()
          cursor = await cursor.continue()
        }
      }
      await tx.done
      for (let i = localStorage.length - 1; i >= 0; i--) {
        const key = localStorage.key(i)
        if (!key?.startsWith(CLOSE_BACKUP) && !key?.startsWith(DELETION)) continue
        try {
          const value: unknown = JSON.parse(localStorage.getItem(key) ?? '')
          const deletion = key.startsWith(DELETION)
          const id = key.slice((deletion ? DELETION : CLOSE_BACKUP).length)
          if (deletion ? validMarker(value, id) && value.userId === userId : validEntry(value) && value.commandId === id && value.userId === userId) localStorage.removeItem(key)
        } catch { /* Unknown ownership must be preserved. */ }
      }
    },
    async conflicts() {
      const rows = (await (await open()).getAll(CONFLICTS)) as Conflict[]
      return rows.filter((row) => belongsTo(row))
    },
    async putConflict(c) {
      const d = await open()
      if (canWrite()) await d.put(CONFLICTS, stamp(c))
    },
    async deleteConflict(pageId) {
      const d = await open()
      if (canWrite()) await d.delete(CONFLICTS, pageId)
    },
  }
}
