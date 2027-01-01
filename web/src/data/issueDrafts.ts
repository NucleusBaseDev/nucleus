// The description of each issue as this tab has it: the tree its editor
// builds on, autosave, a newer description that waits to be taken, and a
// write refused as stale with the copy kept of it (AD-16, AD-17). One object
// owns all of this, since each step decides from the others. Page contents
// have the same in pageDrafts.ts, with small differences.

import type { QueryClient } from '@tanstack/react-query'
import type { Doc } from '../editor/schema/model'
import type { ApiError, IssueChoicesJSON, IssueJSON, SavedJSON } from './client'
import type { HistoryData } from './history'
import type { IssueCache } from './issueCache'
import { issuesErrorCopy } from './issueErrors'
import { EMPTY_DOC, issuesKeys, type IssueDetail, type IssuesEvent } from './issueRows'
import type { ChoiceMarks } from './choiceMarks'
import type { Outbox, OutboxEntry } from './outbox'
import { boundedStorage, type CommandHandler, type CommandQueue } from './queue'
import type { Signals } from './signals'

/** A description write refused as stale: autosave is paused until Reload; the local tree is kept as a version (see Stale in pageDrafts). */
export type StaleDescription = { latest: Doc; latestRevision: number; local: Doc; clean?: boolean; baseRevision?: number; kept?: number; latestBy?: string; keepFailed?: boolean; persisting?: boolean }

/** Conflicts of issue descriptions share the outbox's conflict store under this prefix. */
export const ISSUE_CONFLICT = 'issue:'

const WRITE = 'issues.UpdateDescription'
type DescriptionP = { orgId: string; issueId: string; content: Doc }

const sameTree = (a: unknown, b: unknown) => JSON.stringify(a) === JSON.stringify(b)

type Deps = {
  /** See IssueDrafts.acked. */
  acked: Map<string, number>
  qc: QueryClient
  queue: CommandQueue
  outbox: Outbox
  cache: IssueCache
  signals: Signals<IssuesEvent>
  /** The mark on its choices, which follows the saves here. */
  choices: ChoiceMarks<IssueChoicesJSON>
  /** Keeps a stale copy as a version. */
  history: HistoryData | undefined
}

export class IssueDrafts {
  private readonly deps: Deps
  /** Per issue: the content_revision the held tree is based on (last acknowledged). */
  readonly acked: Map<string, number>
  private readonly stale = new Map<string, StaleDescription>()
  private readonly liveReads = new Set<string>()
  private readonly editorSnapshots = new Map<string, () => Doc | undefined>()
  private readonly saveErrors = new Map<string, string>()
  private readonly savedAt = new Map<string, number>()
  private readonly keptNotice = new Map<string, number>()
  // A newer description a read brought while this tab already held one: offered, never slipped under an editor.
  private readonly incoming = new Map<string, IssueDetail>()

  constructor(deps: Deps) {
    this.deps = deps
    this.acked = deps.acked
  }

  // ---- lifecycle --------------------------------------------------------------

  /** Brings back userId's unresolved stale descriptions, unless the session has moved on. */
  async load(userId: string, isCurrent: () => boolean) {
    const { queue, outbox, signals } = this.deps
    try {
      await queue.waitConflictWrites()
      const conflicts = await boundedStorage(outbox.conflicts())
      if (!isCurrent()) return
      for (const c of conflicts) {
        if (c.userId !== userId || !c.pageId.startsWith(ISSUE_CONFLICT)) continue
        const id = c.pageId.slice(ISSUE_CONFLICT.length)
        if (this.stale.has(id)) continue
        if (c.kept) this.keptNotice.set(id, c.kept)
        else this.stale.set(id, { latest: c.latest as Doc, latestRevision: c.latestRevision, local: c.local as Doc, ...(c.baseRevision !== undefined ? { baseRevision: c.baseRevision } : {}) })
      }
      queue.setExternalStorageError('issue-conflicts', false)
    } catch {
      if (isCurrent()) queue.setExternalStorageError('issue-conflicts', true)
    }
    signals.notify()
  }

  clear() {
    this.liveReads.clear()
    this.editorSnapshots.clear()
    this.acked.clear()
    this.stale.clear()
    this.saveErrors.clear()
    this.savedAt.clear()
    this.keptNotice.clear()
    this.incoming.clear()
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

  registerEditorSnapshot(issueId: string, read: () => Doc | undefined) {
    this.editorSnapshots.set(issueId, read)
    return () => {
      if (this.editorSnapshots.get(issueId) !== read) return
      this.editorSnapshots.delete(issueId)
      this.liveReads.delete(issueId)
    }
  }

  /** The issue view read brought a description: this tab's own writes and stale copies win over it. */
  received(orgId: string, issueId: string, next: IssueDetail, live: boolean) {
    const { qc, signals } = this.deps
    const pending = this.pendingDescription(issueId)
    const detailKey = issuesKeys.issueDetail(orgId, issueId)
    const held = qc.getQueryData<IssueDetail>(detailKey)
    const base = this.acked.get(issueId)
    const stale = this.stale.get(issueId)
    if (stale) {
      if (next.contentRevision > stale.latestRevision) {
        this.stale.set(issueId, { ...stale, latest: next.description, latestRevision: next.contentRevision })
        signals.notify()
      }
      if (!held) qc.setQueryData<IssueDetail>(detailKey, { description: stale.local, contentRevision: stale.baseRevision ?? 0 })
    } else if (pending) {
      qc.setQueryData<IssueDetail>(detailKey, { description: pending, contentRevision: base ?? next.contentRevision })
    } else if (held && base !== undefined && next.contentRevision > base && live && this.editorSnapshots.has(issueId)) {
      this.incoming.delete(issueId)
      this.stale.set(issueId, { latest: next.description, latestRevision: next.contentRevision, baseRevision: base, local: held.description, clean: true })
      const draft = this.editorSnapshots.get(issueId)?.()
      if (draft) this.updateStale(orgId, issueId, draft)
      signals.notify()
    } else {
      this.store(issueId, detailKey, next)
    }
  }

  /**
   * Stores a description read from the server. `acked` is the revision the held
   * tree (and so any editor) builds on: a newer read does not move it, or the
   * next write from the old tree would replace the newer one unnoticed. It waits
   * in `incoming` until the view takes it.
   */
  private store(issueId: string, detailKey: readonly unknown[], next: IssueDetail) {
    const known = this.acked.get(issueId)
    if (known !== undefined && this.deps.qc.getQueryData(detailKey)) {
      // An older answer than what is held changes nothing.
      if (next.contentRevision < known) return
      if (next.contentRevision > known) {
        this.incoming.set(issueId, next)
        this.deps.signals.notify()
        return
      }
    }
    this.hold(issueId, detailKey, next)
  }

  /** Makes a read description the held one: the tree and the base writes build on move together. */
  private hold(issueId: string, detailKey: readonly unknown[], next: IssueDetail) {
    this.incoming.delete(issueId)
    this.acked.set(issueId, next.contentRevision)
    this.deps.qc.setQueryData<IssueDetail>(detailKey, next)
  }

  incomingOf(issueId: string) {
    return this.incoming.get(issueId)
  }

  adoptIncoming(orgId: string, issueId: string): boolean {
    const next = this.incoming.get(issueId)
    if (!next || this.stale.has(issueId) || this.pendingDescription(issueId)) return false
    this.hold(issueId, issuesKeys.issueDetail(orgId, issueId), next)
    this.deps.signals.notify()
    return true
  }

  /** The server's description replaces everything this tab had of it (after a restore). */
  replace(orgId: string, issueId: string, next: IssueDetail) {
    this.stale.delete(issueId)
    this.saveErrors.delete(issueId)
    this.hold(issueId, issuesKeys.issueDetail(orgId, issueId), next)
    this.deps.signals.notify()
  }

  // ---- saving -----------------------------------------------------------------

  /** Autosave: one write per issue in the queue at a time, merged into the newest tree. */
  update(orgId: string, issueId: string, content: Doc, opts: { keepalive?: boolean }) {
    if (this.stale.has(issueId)) return
    const { queue, choices } = this.deps
    this.saveErrors.delete(issueId)
    const earlier = [...queue.entries()].reverse().find((e) => e.name === WRITE && e.target === issueId)
    queue.enqueue({
      orgId,
      name: WRITE,
      target: issueId,
      coalesce: `description:${issueId}${choices.writeKey(issueId)}`,
      baseHint: this.acked.get(issueId) ?? earlier?.baseHint ?? 0,
      payload: { orgId, issueId, content } satisfies DescriptionP,
      keepalive: opts.keepalive,
    })
  }

  saveErrorOf(issueId: string) {
    return this.saveErrors.get(issueId)
  }
  savedAtOf(issueId: string) {
    return this.savedAt.get(issueId)
  }
  savingOf(issueId: string) {
    return this.deps.queue.entries().some((e) => e.target === issueId && e.name === WRITE && e.state !== 'failed')
  }

  private pendingDescription(issueId: string): Doc | undefined {
    let last: Doc | undefined
    for (const e of this.deps.queue.entries()) if (e.name === WRITE && e.target === issueId) last = (e.payload as DescriptionP).content
    return last
  }

  /** A description write (or create) was acknowledged at rev: later queued writes build on it. */
  contentAcked(issueId: string, rev: number) {
    const { queue, choices } = this.deps
    this.acked.set(issueId, rev)
    choices.contentAcked(issueId, rev)
    const waiting = this.incoming.get(issueId)
    if (waiting && waiting.contentRevision <= rev) this.incoming.delete(issueId)
    for (const x of queue.entries()) {
      if (x.name === WRITE && x.target === issueId && !x.sent) queue.update(x, { baseHint: rev })
    }
  }

  // ---- stale and kept copies --------------------------------------------------

  staleOf(issueId: string) {
    return this.stale.get(issueId)
  }

  /** Typing goes on while the notice is open: the local copy follows it, stored like a write. */
  updateStale(orgId: string, issueId: string, content: Doc) {
    const { queue, signals } = this.deps
    const stale = this.stale.get(issueId)
    if (!stale || !stale.clean && sameTree(stale.local, content)) return
    const payload = { orgId, issueId, content }
    if (!queue.updateConflict(WRITE, issueId, payload) &&
      !queue.restoreConflict({ orgId, name: WRITE, target: issueId, payload, baseHint: stale.baseRevision }, stale.latest, stale.latestRevision)) return
    this.stale.set(issueId, { ...stale, local: content, clean: false, kept: undefined })
    signals.notify()
  }

  /** Sends the local copy as a version again; false when it can't be. */
  keepStale(orgId: string, issueId: string) {
    const { queue, history } = this.deps
    const stale = this.stale.get(issueId)
    const base = stale?.baseRevision ?? queue.find((e) => e.name === WRITE && e.target === issueId && e.state === 'conflict')?.baseHint
    if (!stale || base === undefined || !history) return false
    if (queue.find((e) => e.target === `keep:${issueId}` && e.state !== 'failed' && sameTree(e.payload.content, stale.local))) return true
    this.stale.set(issueId, { ...stale, keepFailed: false })
    history.keepAsVersion(orgId, 'issue', issueId, base, stale.local)
    return true
  }

  /** KeepAsVersion answered for a stale description; the kept number is stored until dismissed. */
  keptAs(userId: string, orgId: string, issueId: string, saved: SavedJSON | undefined, keptContent: Doc) {
    const { queue, outbox, signals } = this.deps
    const s = this.stale.get(issueId)
    if (s && !sameTree(s.local, keptContent)) {
      this.stale.set(issueId, { ...s, kept: undefined, latestBy: saved?.latestBy })
      signals.notify()
      return
    }
    if (saved) {
      const n = saved.version.number
      void queue.trackConflictWrite(() => outbox.putConflict({ pageId: ISSUE_CONFLICT + issueId, orgId, userId, latest: null, latestRevision: s?.latestRevision ?? 0, local: null, kept: n })).catch(() => undefined)
      if (s) this.stale.set(issueId, { ...s, kept: n, latestBy: saved.latestBy, keepFailed: false })
      else this.keptNotice.set(issueId, n)
    } else if (s) {
      this.stale.set(issueId, { ...s, keepFailed: true })
    }
    signals.notify()
  }

  keptNoticeOf(issueId: string) {
    return this.keptNotice.get(issueId)
  }
  dismissKept(issueId: string) {
    this.forgetConflict(issueId)
    if (this.keptNotice.delete(issueId)) this.deps.signals.notify()
  }

  /** Reload after a stale write: the latest tree replaces this tab's, and autosave resumes. */
  reloadStale(orgId: string, issueId: string) {
    const { queue, signals } = this.deps
    const s = this.stale.get(issueId)
    if (!s || s.persisting || queue.storageFailed) return
    queue.resolveConflict(WRITE, issueId)
    this.stale.delete(issueId)
    // A kept version stays recorded until its notice is dismissed.
    if (s.kept) this.keptNotice.set(issueId, s.kept)
    else this.forgetConflict(issueId)
    this.saveErrors.delete(issueId)
    this.hold(issueId, issuesKeys.issueDetail(orgId, issueId), { description: s.latest, contentRevision: s.latestRevision })
    signals.notify()
  }

  private forgetConflict(issueId: string) {
    void this.deps.queue.trackConflictWrite(() => this.deps.outbox.deleteConflict(ISSUE_CONFLICT + issueId)).catch(() => undefined)
  }

  // ---- the queued write -------------------------------------------------------

  register() {
    this.deps.queue.register(WRITE, this.handler())
  }

  private handler(): CommandHandler {
    const { qc, cache, signals, choices } = this.deps
    return {
      prepare: (e) => ({ ...e.payload, baseContentRevision: e.baseHint ?? 0 }),
      apply: (e) => {
        const p = e.payload as DescriptionP
        if (e.error?.code === 'stale_revision') {
          const latest = (e.error.details?.content as Doc | undefined) ?? EMPTY_DOC
          const latestRevision = Number(e.error.details?.contentRevision ?? 0)
          this.stale.set(p.issueId, { latest, latestRevision, local: p.content, ...(e.baseHint !== undefined ? { baseRevision: e.baseHint } : {}), ...(e.state !== 'conflict' ? { persisting: true } : {}) })
          this.keptNotice.delete(p.issueId)
        }
        const key = issuesKeys.issueDetail(p.orgId, p.issueId)
        const c = qc.getQueryData<IssueDetail>(key)
        qc.setQueryData<IssueDetail>(key, { description: p.content, contentRevision: c?.contentRevision ?? e.baseHint ?? 0 })
        return undefined
      },
      acked: (e, res) => {
        const i = res as IssueJSON
        this.contentAcked(i.id, i.contentRevision)
        const key = issuesKeys.issueDetail(e.orgId, i.id)
        const c = qc.getQueryData<IssueDetail>(key)
        if (c) qc.setQueryData<IssueDetail>(key, { ...c, contentRevision: i.contentRevision })
        const cur = cache.issue(e.orgId, i.id)
        cache.setIssue(e.orgId, { ...cur, ...i, criteria: i.criteria, pending: false, failed: undefined })
        cache.stalePlaces(e.orgId, i.projectId)
        // The server leaves counting a large description to the next read of the list.
        if (!i.criteria) void qc.invalidateQueries({ queryKey: ['issues', e.orgId, 'issueList', i.projectId], refetchType: 'none' })
        cache.reapplyFor(i.id)
        this.savedAt.set(i.id, Date.now())
        choices.saved(e.orgId, i.id, ((e.sent ?? e.payload) as DescriptionP).content)
        signals.notify()
      },
      rejected: (e, err, isCurrent) => this.refused(e, err, isCurrent),
    }
  }

  /**
   * A stale answer means that someone else saved a newer description: autosave
   * pauses. The local copy is stored first, again while typing goes on, and
   * only then does the queue let go of the write and the copy go to the server
   * as a version. The queue waits for all of it, so this is one async function.
   */
  private async refused(e: OutboxEntry, err: ApiError, isCurrent: () => boolean) {
    const { queue, outbox, signals, history } = this.deps
    const p = e.payload as DescriptionP
    // Choices that were not saved are not marked as done either.
    queue.dropFollowing(e)
    if (err.code !== 'stale_revision') {
      this.saveErrors.set(p.issueId, issuesErrorCopy(err))
      signals.notify()
      return
    }
    const sent = (e.sent ?? e.payload) as DescriptionP
    const latest = (err.details?.content as Doc | undefined) ?? EMPTY_DOC
    const latestRevision = Number(err.details?.contentRevision ?? 0)
    const base = e.baseHint ?? this.acked.get(p.issueId)
    let local = this.editorSnapshots.get(p.issueId)?.() ?? (e.error?.code === 'stale_revision' ? p.content : this.pendingDescription(p.issueId)) ?? sent.content
    queue.retainConflict(e, err, { ...p, content: local })
    this.stale.set(p.issueId, { latest, latestRevision, local, persisting: true })
    signals.notify()
    while (true) {
      await queue.trackConflictWrite(() => outbox.putConflict({ pageId: ISSUE_CONFLICT + p.issueId, orgId: p.orgId, userId: e.userId, latest, latestRevision, local, baseRevision: base }))
      if (!isCurrent()) return
      const newest = this.editorSnapshots.get(p.issueId)?.() ?? (e.payload as DescriptionP).content
      if (sameTree(newest, local)) break
      local = newest
      queue.updateConflict(WRITE, p.issueId, { ...p, content: local })
      this.stale.set(p.issueId, { latest, latestRevision, local, persisting: true })
    }
    this.stale.set(p.issueId, { latest, latestRevision, local, ...(base !== undefined ? { baseRevision: base } : {}) })
    // And a mark that waited for one of them: what it marks isn't saved.
    for (const gone of queue.drop((x) => x.name === WRITE && x.target === p.issueId)) queue.dropFollowing(gone)
    if (base === undefined || !history) this.stale.set(p.issueId, { latest, latestRevision, local, keepFailed: true })
    else history.keepAsVersion(p.orgId, 'issue', p.issueId, base, local)
    signals.notify()
  }
}
