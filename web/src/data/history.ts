// Versions in the AD-16 data layer (story 9): an item's version list
// (cursor-paginated, newest first) and one version's snapshot for preview,
// and the history commands through the one queue. ⌘S and Restore resolve
// with their result; KeepAsVersion (the stale path, AD-17) reports to the
// item's owner (KB or issues) through the callbacks.

import { infiniteQueryOptions, queryOptions, type InfiniteData, type QueryClient } from '@tanstack/react-query'
import type { Doc } from '../editor/schema/model'
import {
  ApiError,
  getVersion,
  getVersions,
  type RestoredJSON,
  type SavedJSON,
  type VersionItemKind,
  type VersionJSON,
  type VersionListJSON,
} from './client'
import { linksKeys } from './links'
import type { OutboxEntry } from './outbox'
import type { CommandQueue } from './queue'

export const historyKeys = {
  item: (orgId: string, kind: VersionItemKind, id: string) => ['history', orgId, kind, id] as const,
  list: (orgId: string, kind: VersionItemKind, id: string) => ['history', orgId, kind, id, 'list'] as const,
  version: (orgId: string, kind: VersionItemKind, id: string, versionId: string) => ['history', orgId, kind, id, 'version', versionId] as const,
}

export const CMD_SAVE = 'history.SaveVersion'
export const CMD_KEEP = 'history.KeepAsVersion'
export const CMD_RESTORE = 'history.RestoreVersion'

type ItemP = { orgId: string; itemKind: VersionItemKind; itemId: string }
type KeepP = ItemP & { baseContentRevision: number; content: Doc }
type RestoreP = ItemP & { versionId: string; baseRevision: number }

/** What the owners of pages and issues learn from history commands. */
export interface HistoryCallbacks {
  /** A KeepAsVersion was acknowledged (saved) or refused (undefined). */
  kept(kind: VersionItemKind, orgId: string, itemId: string, saved: SavedJSON | undefined, content: Doc): void
  /** A restore landed: the item's content and fields changed on the server. */
  restored(kind: VersionItemKind, orgId: string, itemId: string): void | Promise<void>
}

/** UI copy for a field a restore could not put back. */
export function skippedCopy(kind: VersionItemKind, s: { field: string; code: string; reason?: string }): string {
  if (s.field === 'name') return s.reason === 'name_taken' ? 'The page name is now used by another page, so the current name was kept.' : 'The page name could not be restored.'
  if (s.field === 'title') return 'The title could not be restored.'
  if (s.field === 'statusId') return 'That status no longer exists, so the current status was kept.'
  if (s.field === 'typeId') return 'That type no longer exists, so the current type was kept.'
  if (s.field === 'priority') return 'The priority could not be restored.'
  if (s.field.startsWith('custom:')) return 'A custom attribute was deleted or its value no longer fits, so its current value was kept.'
  return `The ${kind}’s ${s.field} could not be restored.`
}

/** A version's row label: "Saved", "Agent edit", … (the kind, in words). */
export function versionKindLabel(kind: VersionJSON['kind'] | string): string {
  switch (kind) {
    case 'save':
      return 'Saved'
    case 'agent':
      return 'Agent edit'
    case 'pre_write':
      return 'Before a change'
    case 'kept_unsaved':
      return 'Kept unsaved edits'
    case 'restore':
      return 'Restored'
    default:
      return kind
  }
}

/** Relative time for version rows ("now", "5 min ago", "2 h ago", or a date). */
export function relativeTime(iso: string, now = Date.now()): string {
  const t = Date.parse(iso)
  if (Number.isNaN(t)) return ''
  const s = Math.max(0, Math.round((now - t) / 1000))
  if (s < 60) return 'now'
  const m = Math.round(s / 60)
  if (m < 60) return `${m} min ago`
  const h = Math.round(m / 60)
  if (h < 24) return `${h} h ago`
  return new Date(t).toLocaleDateString(undefined, { day: 'numeric', month: 'short' })
}

type Waiter = { resolve: (v: unknown) => void; reject: (e: ApiError) => void }

export class HistoryData {
  private readonly qc: QueryClient
  private readonly queue: CommandQueue
  private readonly cb: HistoryCallbacks
  private waiters = new Map<string, Waiter>()

  constructor(qc: QueryClient, queue: CommandQueue, cb: HistoryCallbacks) {
    this.qc = qc
    this.queue = queue
    this.cb = cb
    this.registerHandlers()
  }

  clear() {
    for (const w of this.waiters.values()) w.reject(new ApiError(0, 'unavailable', 'signed out'))
    this.waiters.clear()
  }

  // ---- queries ----------------------------------------------------------------

  versionsQuery(orgId: string, kind: VersionItemKind, id: string) {
    return infiniteQueryOptions({
      queryKey: historyKeys.list(orgId, kind, id),
      queryFn: ({ pageParam, signal }): Promise<VersionListJSON> => getVersions(orgId, kind, id, pageParam || undefined, signal),
      initialPageParam: '',
      getNextPageParam: (last) => last.nextCursor,
      staleTime: 10_000,
    })
  }

  /** Poll only the newest page. A changed head triggers a full, gap-free refresh. */
  versionsHeadQuery(orgId: string, kind: VersionItemKind, id: string) {
    return queryOptions({
      queryKey: [...historyKeys.list(orgId, kind, id), 'head'],
      queryFn: ({ signal }) => getVersions(orgId, kind, id, undefined, signal),
      staleTime: 10_000,
      refetchInterval: 10_000,
    })
  }

  /** Rebuild through the oldest loaded version before replacing the visible list. */
  async refreshLoadedVersions(orgId: string, kind: VersionItemKind, id: string, head: VersionListJSON) {
    const key = historyKeys.list(orgId, kind, id)
    const current = this.qc.getQueryData<InfiniteData<VersionListJSON, string>>(key)
    if (!current) return
    const previous = current.pages.flatMap((page) => page.versions)
    const oldest = previous.at(-1)?.id
    const pages = [head]
    const pageParams = ['']
    const visited = new Set<string>()
    let cursor = head.nextCursor
    while (oldest && !pages.some((page) => page.versions.some((v) => v.id === oldest)) && cursor) {
      if (visited.has(cursor)) throw new Error('history cursor repeated')
      visited.add(cursor)
      const page = await getVersions(orgId, kind, id, cursor)
      pages.push(page)
      pageParams.push(cursor)
      cursor = page.nextCursor
    }
    // A concurrent Show older or refresh owns the newer cache; try again on
    // the next head poll instead of overwriting its newly loaded pages.
    if (this.qc.getQueryData(key) === current) this.qc.setQueryData(key, { pages, pageParams })
  }

  versionQuery(orgId: string, kind: VersionItemKind, id: string, versionId: string) {
    return queryOptions({
      queryKey: historyKeys.version(orgId, kind, id, versionId),
      queryFn: ({ signal }) => getVersion(orgId, kind, id, versionId, signal),
      // A version never changes, and one that is gone stays gone: a refusal is an answer, not retried (FEN-210).
      staleTime: Infinity,
      retry: (n, err) => !(err instanceof ApiError && err.status > 0 && err.status < 500) && n < 1,
    })
  }

  // ---- commands ---------------------------------------------------------------

  private wait<T>(e: OutboxEntry) {
    return new Promise<T>((resolve, reject) => this.waiters.set(e.commandId, { resolve: resolve as (v: unknown) => void, reject }))
  }

  /** ⌘S: queued behind the item's pending writes, so it snapshots what this tab saved. */
  saveVersion(orgId: string, kind: VersionItemKind, itemId: string): Promise<SavedJSON> {
    const e = this.queue.enqueue({ orgId, name: CMD_SAVE, target: itemId, payload: { orgId, itemKind: kind, itemId } satisfies ItemP })
    return this.wait<SavedJSON>(e)
  }

  /**
   * Restores a version against baseRevision, the item revision the user
   * chose it at (a later replay of a changed item is `stale_revision`).
   * Resolves once the server answered and the owner reloaded the item.
   */
  restore(orgId: string, kind: VersionItemKind, itemId: string, versionId: string, baseRevision: number): Promise<RestoredJSON> {
    const e = this.queue.enqueue({
      orgId,
      name: CMD_RESTORE,
      target: itemId,
      payload: { orgId, itemKind: kind, itemId, versionId, baseRevision } satisfies RestoreP,
    })
    return this.wait<RestoredJSON>(e)
  }

  /** Resolves once no command for the item is waiting to be sent or answered (failed ones aside). */
  settled(itemId: string): Promise<void> {
    return new Promise((resolve) => {
      let unsubscribe: (() => void) | undefined
      const check = () => {
        if (this.queue.entries().some((e) => e.target === itemId && e.state !== 'failed')) return false
        unsubscribe?.()
        resolve()
        return true
      }
      if (!check()) unsubscribe = this.queue.subscribe(() => void check())
    })
  }

  /** Reads the item again from the server (after a refused restore, so its revision is current). */
  reload(kind: VersionItemKind, orgId: string, itemId: string) {
    return Promise.resolve(this.cb.restored(kind, orgId, itemId))
  }

  /** The stale path (AD-17): keeps this tab's tree as a kept_unsaved version at its base. */
  keepAsVersion(orgId: string, kind: VersionItemKind, itemId: string, baseContentRevision: number, content: Doc) {
    this.queue.enqueue({
      orgId,
      name: CMD_KEEP,
      target: `keep:${itemId}`,
      payload: { orgId, itemKind: kind, itemId, baseContentRevision, content } satisfies KeepP,
    })
  }

  // ---- handlers ---------------------------------------------------------------

  private settle(e: OutboxEntry, result: unknown, err?: ApiError) {
    const w = this.waiters.get(e.commandId)
    if (!w) return
    this.waiters.delete(e.commandId)
    if (err) w.reject(err)
    else w.resolve(result)
  }

  /** After repeated 5xx: the waiter learns at once, and the command leaves the queue (the user tries again). */
  private failedEntry(e: OutboxEntry, err: ApiError) {
    this.settle(e, undefined, err)
    queueMicrotask(() => this.queue.discard(e.commandId))
  }

  private invalidateList(p: ItemP) {
    void this.qc.invalidateQueries({ queryKey: historyKeys.list(p.orgId, p.itemKind, p.itemId) })
  }

  private registerHandlers() {
    const q = this.queue
    q.register(CMD_SAVE, {
      acked: (e, res) => {
        this.invalidateList(e.payload as ItemP)
        this.settle(e, res)
      },
      rejected: (e, err) => this.settle(e, undefined, err),
      failed: (e, err) => this.failedEntry(e, err),
    })
    q.register(CMD_KEEP, {
      acked: (e, res) => {
        const p = e.payload as KeepP
        this.invalidateList(p)
        this.cb.kept(p.itemKind, p.orgId, p.itemId, res as SavedJSON, p.content)
      },
      rejected: (e) => {
        const p = e.payload as KeepP
        this.cb.kept(p.itemKind, p.orgId, p.itemId, undefined, p.content)
      },
      failed: (e, err) => {
        const p = e.payload as KeepP
        this.failedEntry(e, err)
        this.cb.kept(p.itemKind, p.orgId, p.itemId, undefined, p.content)
      },
    })
    q.register(CMD_RESTORE, {
      acked: (e, res) => {
        const p = e.payload as RestoreP
        this.invalidateList(p)
        // Content, names, titles and statuses changed: link reads and the title index follow.
        void this.qc.invalidateQueries({ queryKey: linksKeys.all(p.orgId) })
        void Promise.resolve(this.cb.restored(p.itemKind, p.orgId, p.itemId))
          .catch(() => undefined)
          .then(() => this.settle(e, res))
      },
      rejected: (e, err) => this.settle(e, undefined, err),
      failed: (e, err) => this.failedEntry(e, err),
    })
  }
}
