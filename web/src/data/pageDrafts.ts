// The content of each page as this tab has it: the tree its editor builds
// on, autosave, a newer tree that waits to be taken, and a write refused as
// stale with the copy kept of it (AD-16, AD-17). One object owns all of
// this, since each step decides from the others. Issue descriptions have the
// same in issueDrafts.ts, with small differences.

import type { QueryClient } from '@tanstack/react-query'
import type { Doc } from '../editor/schema/model'
import type { ApiError, PageChoicesJSON, PageMetaJSON, SavedJSON } from './client'
import { ISSUE_CONFLICT } from './issueDrafts'
import { kbErrorCopy } from './kbErrors'
import { EMPTY_DOC, kbKeys, type KbEvent, type PageContent } from './kbRows'
import type { KbTree } from './kbTree'
import type { ChoiceMarks } from './choiceMarks'
import type { Outbox, OutboxEntry } from './outbox'
import { boundedStorage, type CommandHandler, type CommandQueue } from './queue'
import type { Signals } from './signals'

/**
 * A content write refused as stale: autosave is paused for the page until
 * Reload. The local tree is sent as KeepAsVersion (AD-17): `kept` is its
 * version number once acknowledged, `latestBy` who saved the newer one,
 * and `keepFailed` set when the server refused to keep it.
 */
export type Stale = { latest: Doc; latestRevision: number; local: Doc; clean?: boolean; baseRevision?: number; kept?: number; latestBy?: string; keepFailed?: boolean; persisting?: boolean }

const WRITE = 'kb.UpdatePageContent'
type ContentP = { orgId: string; pageId: string; content: Doc }

const sameTree = (a: unknown, b: unknown) => JSON.stringify(a) === JSON.stringify(b)

type Deps = {
  /** See PageDrafts.acked. */
  acked: Map<string, number>
  qc: QueryClient
  queue: CommandQueue
  outbox: Outbox
  tree: KbTree
  signals: Signals<KbEvent>
  /** The mark on its choices, which follows the saves here. */
  choices: ChoiceMarks<PageChoicesJSON>
  /** Keeps a stale copy, based on revision `base`, as a version. */
  keepAsVersion: (orgId: string, pageId: string, base: number, content: Doc) => void
}

export class PageDrafts {
  private readonly deps: Deps
  /** Per page: the content_revision this tab's tree is based on (last acknowledged). */
  readonly acked: Map<string, number>
  private readonly stale = new Map<string, Stale>()
  private readonly liveReads = new Set<string>()
  private readonly editorSnapshots = new Map<string, () => Doc | undefined>()
  private readonly saveErrors = new Map<string, string>()
  private readonly savedAt = new Map<string, number>()
  /** After Reload: "Your edits were kept as version {n}." until dismissed. */
  private readonly keptNotice = new Map<string, number>()
  /** Newer trees than the held ones, waiting for an open page to take them. */
  private readonly incoming = new Map<string, PageContent>()

  constructor(deps: Deps) {
    this.deps = deps
    this.acked = deps.acked
  }

  // ---- lifecycle --------------------------------------------------------------

  /** Brings back userId's unresolved stale pages, unless the session has moved on. */
  async load(userId: string, isCurrent: () => boolean) {
    const { queue, outbox, signals } = this.deps
    try {
      await queue.waitConflictWrites()
      const conflicts = await boundedStorage(outbox.conflicts())
      if (!isCurrent()) return
      for (const c of conflicts) {
        if (c.userId !== userId || c.pageId.startsWith(ISSUE_CONFLICT)) continue
        if (this.stale.has(c.pageId)) continue
        if (c.kept) this.keptNotice.set(c.pageId, c.kept)
        else this.stale.set(c.pageId, { latest: c.latest as Doc, latestRevision: c.latestRevision, local: c.local as Doc, ...(c.baseRevision !== undefined ? { baseRevision: c.baseRevision } : {}) })
      }
      queue.setExternalStorageError('page-conflicts', false)
    } catch {
      if (isCurrent()) queue.setExternalStorageError('page-conflicts', true)
    }
    signals.notify()
  }

  /** Forgets the open editors, so nothing asks them for their text any more. */
  forgetEditors() {
    this.liveReads.clear()
    this.editorSnapshots.clear()
  }

  /** Forgets the texts and what is known about them, but not the open editors. */
  clear() {
    this.acked.clear()
    this.stale.clear()
    this.incoming.clear()
    this.saveErrors.clear()
    this.savedAt.clear()
    this.keptNotice.clear()
  }

  // ---- reads ------------------------------------------------------------------

  /** Keep a live read from replacing a tree that is already open. */
  markLiveRead(id: string) {
    if (this.editorSnapshots.has(id)) this.liveReads.add(id)
  }
  /** Whether the read that just came in was asked for by a live event; asks once. */
  takeLiveRead(id: string) {
    return this.liveReads.delete(id)
  }

  registerEditorSnapshot(pageId: string, read: () => Doc | undefined) {
    this.editorSnapshots.set(pageId, read)
    return () => {
      if (this.editorSnapshots.get(pageId) !== read) return
      this.editorSnapshots.delete(pageId)
      this.liveReads.delete(pageId)
    }
  }

  /** A read brought `next`: the tree to hold, where this tab's own writes and stale copies win over it. */
  received(orgId: string, pageId: string, next: PageContent, live: boolean): PageContent {
    const { qc, signals } = this.deps
    const held = qc.getQueryData<PageContent>(kbKeys.pageContent(orgId, pageId))
    const base = this.acked.get(pageId)
    const stale = this.stale.get(pageId)
    if (stale) {
      this.incoming.delete(pageId)
      if (next.contentRevision > stale.latestRevision) {
        this.stale.set(pageId, { ...stale, latest: next.content, latestRevision: next.contentRevision })
        signals.notify()
      }
      return held ?? { content: stale.local, contentRevision: stale.baseRevision ?? 0 }
    }
    // A write could have been queued or acknowledged during the read.
    const local = this.pendingContent(pageId)
    if (local) return { content: local, contentRevision: base ?? next.contentRevision }
    if (held && base !== undefined && next.contentRevision < base) return held
    // An open editor still builds on the held tree: moving `acked` under it
    // would let its next save replace the newer one unnoticed.
    if (held && base !== undefined && next.contentRevision > base && this.editorSnapshots.has(pageId)) {
      if (live) {
        this.incoming.delete(pageId)
        this.stale.set(pageId, { latest: next.content, latestRevision: next.contentRevision, baseRevision: base, local: held.content, clean: true })
        const draft = this.editorSnapshots.get(pageId)?.()
        if (draft) this.updateStale(orgId, pageId, draft)
      } else {
        this.incoming.set(pageId, next)
      }
      signals.notify()
      return held
    }
    this.incoming.delete(pageId)
    this.acked.set(pageId, next.contentRevision)
    return next
  }

  /** Makes a tree the held one: the content and the base writes build on move together. */
  private hold(orgId: string, pageId: string, next: PageContent) {
    this.incoming.delete(pageId)
    this.acked.set(pageId, next.contentRevision)
    this.deps.qc.setQueryData<PageContent>(kbKeys.pageContent(orgId, pageId), next)
  }

  incomingOf(pageId: string) {
    return this.incoming.get(pageId)
  }

  adoptIncoming(orgId: string, pageId: string): boolean {
    const next = this.incoming.get(pageId)
    if (!next || this.stale.has(pageId) || this.pendingContent(pageId)) return false
    if (next.contentRevision <= (this.acked.get(pageId) ?? 0)) return false
    this.hold(orgId, pageId, next)
    this.deps.signals.notify()
    return true
  }

  /** The server's tree replaces everything this tab had of the page (after a restore). */
  replace(orgId: string, pageId: string, next: PageContent) {
    this.stale.delete(pageId)
    this.saveErrors.delete(pageId)
    this.hold(orgId, pageId, next)
    this.deps.signals.notify()
  }

  // ---- saving -----------------------------------------------------------------

  /** Autosave: one content write per page in the queue at a time, merged into the newest tree. */
  update(orgId: string, pageId: string, content: Doc, opts: { keepalive?: boolean }) {
    if (this.stale.has(pageId)) return
    const { queue, choices } = this.deps
    this.saveErrors.delete(pageId)
    const earlier = [...queue.entries()].reverse().find((e) => e.name === WRITE && e.target === pageId)
    queue.enqueue({
      orgId,
      name: WRITE,
      target: pageId,
      coalesce: `content:${pageId}${choices.writeKey(pageId)}`,
      baseHint: this.acked.get(pageId) ?? earlier?.baseHint ?? 0,
      payload: { orgId, pageId, content } satisfies ContentP,
      keepalive: opts.keepalive,
    })
  }

  saveErrorOf(pageId: string) {
    return this.saveErrors.get(pageId)
  }
  savedAtOf(pageId: string) {
    return this.savedAt.get(pageId)
  }
  /** The server has stored the page as this tab has it. */
  noteSaved(pageId: string) {
    this.savedAt.set(pageId, Date.now())
  }

  /** The newest tree of the page that waits in the queue. */
  pendingContent(pageId: string): Doc | undefined {
    let last: Doc | undefined
    for (const e of this.deps.queue.entries()) if (e.name === WRITE && e.target === pageId) last = (e.payload as ContentP).content
    return last
  }

  /** A content write (or create) was acknowledged at rev: later queued writes to the page build on it. */
  contentAcked(pageId: string, rev: number) {
    const { queue, choices } = this.deps
    this.acked.set(pageId, rev)
    choices.contentAcked(pageId, rev)
    const waiting = this.incoming.get(pageId)
    if (waiting && waiting.contentRevision <= rev) this.incoming.delete(pageId)
    for (const x of queue.entries()) {
      if (x.name === WRITE && x.target === pageId && !x.sent) queue.update(x, { baseHint: rev })
    }
  }

  // ---- stale and kept copies --------------------------------------------------

  staleOf(pageId: string) {
    return this.stale.get(pageId)
  }

  /** Typing goes on while the notice is open: the local copy follows it, stored like a write. */
  updateStale(orgId: string, pageId: string, content: Doc) {
    const { queue, signals } = this.deps
    const stale = this.stale.get(pageId)
    if (!stale || !stale.clean && sameTree(stale.local, content)) return
    const payload = { orgId, pageId, content }
    if (!queue.updateConflict(WRITE, pageId, payload) &&
      !queue.restoreConflict({ orgId, name: WRITE, target: pageId, payload, baseHint: stale.baseRevision }, stale.latest, stale.latestRevision)) return
    this.stale.set(pageId, { ...stale, local: content, clean: false, kept: undefined })
    signals.notify()
  }

  /** Sends the local copy as a version again; false when it can't be. */
  keepStale(orgId: string, pageId: string) {
    const { queue } = this.deps
    const stale = this.stale.get(pageId)
    const base = stale?.baseRevision ?? queue.find((e) => e.name === WRITE && e.target === pageId && e.state === 'conflict')?.baseHint
    if (!stale || base === undefined) return false
    if (queue.find((e) => e.target === `keep:${pageId}` && e.state !== 'failed' && sameTree(e.payload.content, stale.local))) return true
    this.stale.set(pageId, { ...stale, keepFailed: false })
    this.deps.keepAsVersion(orgId, pageId, base, stale.local)
    return true
  }

  /** KeepAsVersion answered: the kept version (or a refusal) for the stale page. */
  keptAs(userId: string, orgId: string, pageId: string, saved: SavedJSON | undefined, keptContent: Doc) {
    const { queue, outbox, signals } = this.deps
    const s = this.stale.get(pageId)
    if (s && !sameTree(s.local, keptContent)) {
      this.stale.set(pageId, { ...s, kept: undefined, latestBy: saved?.latestBy })
      signals.notify()
      return
    }
    if (saved) {
      // The edits are safe in a version: the stored conflict now only remembers its number, until dismissed.
      const n = saved.version.number
      void queue.trackConflictWrite(() => outbox.putConflict({ pageId, orgId, userId, latest: null, latestRevision: s?.latestRevision ?? 0, local: null, kept: n })).catch(() => undefined)
      if (s) this.stale.set(pageId, { ...s, kept: n, latestBy: saved.latestBy, keepFailed: false })
      else this.keptNotice.set(pageId, n)
    } else if (s) {
      this.stale.set(pageId, { ...s, keepFailed: true })
    }
    signals.notify()
  }

  keptNoticeOf(pageId: string) {
    return this.keptNotice.get(pageId)
  }
  dismissKept(pageId: string) {
    this.forgetConflict(pageId)
    if (this.keptNotice.delete(pageId)) this.deps.signals.notify()
  }

  /** Reload after a stale write: the latest tree replaces this tab's, and autosave resumes. */
  reloadStale(orgId: string, pageId: string) {
    const { queue, signals } = this.deps
    const s = this.stale.get(pageId)
    if (!s || s.persisting || queue.storageFailed) return
    queue.resolveConflict(WRITE, pageId)
    this.stale.delete(pageId)
    // A kept version stays recorded until its notice is dismissed.
    if (s.kept) this.keptNotice.set(pageId, s.kept)
    else this.forgetConflict(pageId)
    this.saveErrors.delete(pageId)
    this.hold(orgId, pageId, { content: s.latest, contentRevision: s.latestRevision })
    signals.notify()
  }

  private forgetConflict(pageId: string) {
    void this.deps.queue.trackConflictWrite(() => this.deps.outbox.deleteConflict(pageId)).catch(() => undefined)
  }

  // ---- the queued write -------------------------------------------------------

  register() {
    this.deps.queue.register(WRITE, this.handler())
  }

  private handler(): CommandHandler {
    const { qc, tree, choices } = this.deps
    return {
      // The base is taken at send time: the last content_revision acknowledged for this tab's tree.
      prepare: (e) => ({ ...e.payload, baseContentRevision: e.baseHint ?? 0 }),
      apply: (e) => {
        const p = e.payload as ContentP
        if (e.error?.code === 'stale_revision') {
          const latest = (e.error.details?.content as Doc | undefined) ?? EMPTY_DOC
          const latestRevision = Number(e.error.details?.contentRevision ?? 0)
          this.stale.set(p.pageId, { latest, latestRevision, local: p.content, ...(e.baseHint !== undefined ? { baseRevision: e.baseHint } : {}), ...(e.state !== 'conflict' ? { persisting: true } : {}) })
          this.keptNotice.delete(p.pageId)
        }
        const key = kbKeys.pageContent(p.orgId, p.pageId)
        const c = qc.getQueryData<PageContent>(key)
        qc.setQueryData<PageContent>(key, { content: p.content, contentRevision: c?.contentRevision ?? e.baseHint ?? 0 })
        return undefined
      },
      acked: (e, res) => {
        const m = res as PageMetaJSON
        this.contentAcked(m.id, m.contentRevision)
        const key = kbKeys.pageContent(e.orgId, m.id)
        const c = qc.getQueryData<PageContent>(key)
        if (c) qc.setQueryData<PageContent>(key, { ...c, contentRevision: m.contentRevision })
        const cur = tree.pageMeta(e.orgId, m.id)
        tree.setPageMeta(e.orgId, { ...cur, ...m, pending: false, failed: undefined })
        tree.reapplyFor(m.id)
        this.noteSaved(m.id)
        choices.saved(e.orgId, m.id, ((e.sent ?? e.payload) as ContentP).content)
      },
      rejected: (e, err, isCurrent) => this.refused(e, err, isCurrent),
    }
  }

  /**
   * The server already treats a retry of this tab's own tree as saved, so a
   * stale answer means someone else's newer tree. Autosave pauses: nothing
   * newer is ever written over. The local copy is stored first, again while
   * typing goes on, and only then does the queue let go of the write and the
   * copy go to the server as a version. The queue waits for all of it, so
   * this is one async function.
   */
  private async refused(e: OutboxEntry, err: ApiError, isCurrent: () => boolean) {
    const { queue, outbox, signals } = this.deps
    const p = e.payload as ContentP
    // Choices that were not saved are not marked as done either.
    queue.dropFollowing(e)
    if (err.code !== 'stale_revision') {
      this.saveErrors.set(p.pageId, kbErrorCopy(err))
      signals.notify()
      return
    }
    const sent = (e.sent ?? e.payload) as ContentP
    const latest = (err.details?.content as Doc | undefined) ?? EMPTY_DOC
    const latestRevision = Number(err.details?.contentRevision ?? 0)
    const base = e.baseHint ?? this.acked.get(p.pageId)
    let local = this.editorSnapshots.get(p.pageId)?.() ?? (e.error?.code === 'stale_revision' ? p.content : this.pendingContent(p.pageId)) ?? sent.content
    queue.retainConflict(e, err, { ...p, content: local })
    this.stale.set(p.pageId, { latest, latestRevision, local, persisting: true })
    signals.notify()
    while (true) {
      await queue.trackConflictWrite(() => outbox.putConflict({ pageId: p.pageId, orgId: p.orgId, userId: e.userId, latest, latestRevision, local, baseRevision: base }))
      if (!isCurrent()) return
      const newest = this.editorSnapshots.get(p.pageId)?.() ?? (e.payload as ContentP).content
      if (sameTree(newest, local)) break
      local = newest
      queue.updateConflict(WRITE, p.pageId, { ...p, content: local })
      this.stale.set(p.pageId, { latest, latestRevision, local, persisting: true })
    }
    // Kept until resolved, so the notice comes back after a reload.
    this.stale.set(p.pageId, { latest, latestRevision, local, ...(base !== undefined ? { baseRevision: base } : {}) })
    // And a mark that waited for one of them: what it marks isn't saved.
    for (const gone of queue.drop((x) => x.name === WRITE && x.target === p.pageId)) queue.dropFollowing(gone)
    // The edits are kept as a version before anything else (AD-17); a
    // replayed write found stale at startup takes the same path (AD-16).
    // The base is the revision this tab's tree builds on; never guessed.
    if (base === undefined) this.stale.set(p.pageId, { latest, latestRevision, local, keepFailed: true })
    else this.deps.keepAsVersion(p.orgId, p.pageId, base, local)
    signals.notify()
  }
}
