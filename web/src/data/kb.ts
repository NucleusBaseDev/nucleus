// The knowledge base in the AD-16 data layer: rows cached once each, the
// tree as ids only, and every write through the one command queue.
//
// KbData is what the screens use: one object per query client, which also
// holds the queue and the data of issues, links and versions. It keeps the
// session and the plain actions. Each topic has a module of its own:
//  - kbRows (types and query keys), kbTree (cached rows and the tree);
//  - pageRead (reading one page), pageDrafts (its content: autosave, stale
//    and kept copies);
//  - kbCreates (creating folders and pages), kbFields (field changes and
//    their undo);
//  - kbInput (checks before sending), kbErrors (words for a refusal),
//    docText (the text of a tree).

import type { QueryClient } from '@tanstack/react-query'
import type { Doc } from '../editor/schema/model'
import { ChoiceMarks } from './choiceMarks'
import { command, getPage, tabId, type PageChoicesJSON, type SavedJSON, type Tag } from './client'
import { HistoryData } from './history'
import { IssuesData } from './issues'
import { KbCreates, type CreateFolderOptions, type CreatePageOptions } from './kbCreates'
import { registerKbFields, type ItemKind, type MoveFolderP, type MovePageP, type PurposeP, type RenameFolderP, type RenamePageP, type TagP, type TemplateP } from './kbFields'
import { kbErrorCopy } from './kbErrors'
import type { KbEvent } from './kbRows'
import { KbTree } from './kbTree'
import { LinksData } from './links'
import { idbOutbox, type Outbox } from './outbox'
import { PageDrafts } from './pageDrafts'
import { PageRead } from './pageRead'
import { boundedStorage, CommandQueue, webLocks, type TabLocks, type Transport } from './queue'
import { Signals } from './signals'
import { UndoLog } from './undo'

export { docText } from './docText'
export { kbErrorCopy } from './kbErrors'
export { MAX_PURPOSE, nameProblem, purposeProblem } from './kbInput'
export { EMPTY_DOC, kbKeys, type FolderRow, type KbEvent, type PageAi, type PageContent, type PageMetaRow, type TreeIds } from './kbRows'
export type { Stale } from './pageDrafts'

export interface KbDataOptions {
  transport?: Transport
  outbox?: Outbox
  retryDelays?: number[]
  maxServerRetries?: number
  /** This tab (default: the client's tab id) and tab liveness (default: Web Locks). */
  tabId?: string
  locks?: TabLocks | null
}

const defaultTransport: Transport = async (name, payload, commandId, opts) => (await command(name, payload, commandId, opts)).result

export class KbData {
  readonly queue: CommandQueue
  /** Projects and issues share the one queue (AD-16). */
  readonly issues: IssuesData
  /** Links, backlinks and the title index ride the same queue. */
  readonly links: LinksData
  /** Versions: ⌘S, KeepAsVersion and Restore ride the same queue. */
  readonly history: HistoryData
  /** Takes back the last status change, move or trash. */
  readonly undo: UndoLog
  /** Marking the choices on a page as done. */
  readonly choices: ChoiceMarks<PageChoicesJSON>

  private readonly qc: QueryClient
  private readonly outbox: Outbox
  private readonly signals = new Signals<KbEvent>()
  private readonly tree: KbTree
  private readonly drafts: PageDrafts
  private readonly read: PageRead
  private readonly creates: KbCreates
  private userId: string | undefined
  private session = 0
  private clearing: Promise<unknown> | undefined
  private startRequest = 0

  constructor(qc: QueryClient, opts: KbDataOptions = {}) {
    const { signals } = this
    const outbox = opts.outbox ?? idbOutbox()
    const queue = new CommandQueue({
      transport: opts.transport ?? defaultTransport,
      outbox,
      tabId: opts.tabId ?? tabId,
      locks: opts.locks === null ? undefined : (opts.locks ?? webLocks()),
      retryDelays: opts.retryDelays,
      maxServerRetries: opts.maxServerRetries,
    })
    const tree = new KbTree(qc, queue)
    const acked = new Map<string, number>()
    const choices = new ChoiceMarks<PageChoicesJSON>('page', {
      qc, queue, acked,
      read: async (orgId, id) => {
        const page = await getPage(orgId, id)
        return { mark: page.choicesDone, content: page.content as Doc }
      },
      keepRow: (orgId, answer) => {
        const { choicesDone: _, ...row } = answer
        tree.setPageMeta(orgId, { ...tree.pageMeta(orgId, row.id), ...row, pending: false, failed: undefined })
        tree.reapplyFor(row.id)
      },
      errorCopy: kbErrorCopy,
    })
    const drafts = new PageDrafts({
      qc, queue, outbox, tree, signals, acked, choices,
      keepAsVersion: (orgId, pageId, base, content) => this.history.keepAsVersion(orgId, 'page', pageId, base, content),
    })
    this.qc = qc
    this.outbox = outbox
    this.queue = queue
    this.tree = tree
    this.drafts = drafts
    this.choices = choices
    this.read = new PageRead({ qc, queue, tree, drafts, choices })
    this.creates = new KbCreates({ qc, queue, tree, drafts, signals })
    this.creates.register()
    registerKbFields({ qc, queue, tree, signals })
    drafts.register()
    choices.register()
    this.history = new HistoryData(qc, queue, {
      kept: (kind, orgId, id, saved, content) => (kind === 'page' ? this.keptAs(orgId, id, saved, content) : this.issues.keptAs(orgId, id, saved, content)),
      restored: (kind, orgId, id) => (kind === 'page' ? this.reloadFromServer(orgId, id) : this.issues.reloadFromServer(orgId, id)),
    })
    this.issues = new IssuesData(qc, queue, outbox, this.history)
    this.links = new LinksData(qc, queue)
    this.undo = new UndoLog({ qc, queue, tree, issues: this.issues })
    queue.subscribe(() => signals.notify())
    // Back online: waiting commands go now rather than at their next backoff.
    if (typeof window !== 'undefined') window.addEventListener('online', () => queue.retryNow())
  }

  /** The revisions this tab's trees build on; tests set one in place of a read. */
  protected get acked() {
    return this.drafts.acked
  }

  // ---- subscriptions ----------------------------------------------------------

  subscribe(fn: () => void) {
    return this.signals.subscribe(fn)
  }
  snapshot() {
    return this.signals.snapshot()
  }
  onEvent(fn: (e: KbEvent) => void) {
    return this.signals.onEvent(fn)
  }

  // ---- lifecycle --------------------------------------------------------------

  async discardForRestore(outgoing?: string) {
    this.session++
    this.startRequest++
    this.queue.discardForRestore()
    this.qc.clear()
    if (outgoing && this.outbox.discardEpoch) await boundedStorage(this.outbox.discardEpoch(outgoing))
  }

  /** Starts the queue for userId and brings back stale pages still unresolved. */
  async start(userId: string) {
    const request = ++this.startRequest
    if (this.clearing) {
      const clearing = this.clearing, session = this.session
      try { await boundedStorage(clearing) } catch {
        if (request !== this.startRequest) return
        this.queue.setExternalStorageError('clearing', true)
        void clearing.then(() => { if (this.session === session && this.startRequest === request) void this.start(userId) })
        return
      }
    }
    if (request !== this.startRequest) return
    this.queue.setExternalStorageError('clearing', false)
    if (this.userId !== userId) {
      const previous = this.userId
      this.userId = userId
      const session = ++this.session
      if (previous !== undefined) {
        const switching = this.queue.switchSession()
        this.drafts.forgetEditors()
        this.drafts.clear()
        this.history.clear()
        this.issues.clear()
        this.links.clear()
        this.undo.clear()
        await switching
      }
      if (this.session !== session) return
      await this.loadConflicts(userId)
      if (this.session !== session) return
      await this.issues.load(userId)
      if (this.session !== session) return
      this.signals.notify()
    }
    return this.queue.start(userId)
  }

  private loadConflicts(userId: string): Promise<void> {
    const session = this.session
    return this.drafts.load(userId, () => this.session === session && this.userId === userId)
  }

  async retryStorage() {
    const userId = this.userId
    const session = this.session
    if (userId) {
      await this.loadConflicts(userId)
      if (this.session !== session) return
      await this.issues.load(userId)
      if (this.session !== session) return
    }
    await this.queue.retryStorage()
  }

  /** A failed command still waiting on target (Retry or Discard), if any. */
  failedFor(target: string) {
    return this.queue.find((e) => e.target === target && e.state === 'failed')
  }

  /** Sign-out: the outbox and every local KB state go. */
  async clear(signingOut = this.userId) {
    this.startRequest++
    this.userId = undefined
    this.session++
    this.drafts.forgetEditors()
    const clearing = this.queue.clear(signingOut)
    this.clearing = clearing
    const marked = this.queue.signOutMarked
    this.drafts.clear()
    this.history.clear()
    this.issues.clear()
    this.links.clear()
    this.undo.clear()
    this.signals.notify()
    void clearing.then(() => { if (this.clearing === clearing) this.clearing = undefined })
    try { return await boundedStorage(clearing) } catch {
      this.queue.setExternalStorageError('clearing', true)
      return marked
    }
  }

  // ---- cached rows and queries ------------------------------------------------

  folder(orgId: string, id: string) {
    return this.tree.folder(orgId, id)
  }
  pageMeta(orgId: string, id: string) {
    return this.tree.pageMeta(orgId, id)
  }
  treeQuery(orgId: string, wsId: string) {
    return this.tree.query(orgId, wsId)
  }
  pageQuery(orgId: string, pageId: string) {
    return this.read.query(orgId, pageId)
  }
  /** Reads the page again from the server (after a restore): the tree, the counters and the row. */
  reloadFromServer(orgId: string, pageId: string): Promise<void> {
    return this.read.reload(orgId, pageId)
  }

  // ---- page content -----------------------------------------------------------

  /** Autosave: one content write per page in the queue at a time, merged into the newest tree. */
  updateContent(orgId: string, pageId: string, content: Doc, opts: { keepalive?: boolean } = {}) {
    this.drafts.update(orgId, pageId, content, opts)
  }
  registerEditorSnapshot(pageId: string, read: () => Doc | undefined) {
    return this.drafts.registerEditorSnapshot(pageId, read)
  }
  /** Keep a live read from replacing a tree that is already open. */
  markLiveRead(id: string) {
    this.drafts.markLiveRead(id)
  }
  /** A newer tree than the one held, waiting to be taken. */
  incomingOf(pageId: string) {
    return this.drafts.incomingOf(pageId)
  }
  /**
   * Takes the newer tree: the caller rebuilds its editor from it. Not while
   * this tab has writes of its own waiting: those meet the stale notice.
   */
  adoptIncoming(orgId: string, pageId: string) {
    return this.drafts.adoptIncoming(orgId, pageId)
  }
  saveErrorOf(pageId: string) {
    return this.drafts.saveErrorOf(pageId)
  }
  savedAtOf(pageId: string) {
    return this.drafts.savedAtOf(pageId)
  }
  /** Whether a content or create write for the page is still with the queue. */
  savingOf(pageId: string) {
    return this.queue.entries().some((e) => e.target === pageId && e.state !== 'failed')
  }
  staleOf(pageId: string) {
    return this.drafts.staleOf(pageId)
  }
  updateStaleContent(orgId: string, pageId: string, content: Doc) {
    this.drafts.updateStale(orgId, pageId, content)
  }
  keepStale(orgId: string, pageId: string) {
    return this.drafts.keepStale(orgId, pageId)
  }
  /** Reload after a stale write: the latest tree replaces this tab's, and autosave resumes. */
  reloadStale(orgId: string, pageId: string) {
    this.drafts.reloadStale(orgId, pageId)
  }
  /** KeepAsVersion answered: the kept version (or a refusal) for the stale page. */
  keptAs(orgId: string, pageId: string, saved: SavedJSON | undefined, keptContent: Doc) {
    this.drafts.keptAs(this.userId ?? '', orgId, pageId, saved, keptContent)
  }
  /** The version number this tab's kept edits got, shown after Reload until dismissed. */
  keptNoticeOf(pageId: string) {
    return this.drafts.keptNoticeOf(pageId)
  }
  dismissKept(pageId: string) {
    this.drafts.dismissKept(pageId)
  }

  // ---- actions ----------------------------------------------------------------

  /**
   * autoName: the name is a default ("New folder", "Untitled"): if another
   * tab took it first, the next free one ("New folder 2") is tried.
   */
  createFolder(orgId: string, parentId: string, name: string, opts: CreateFolderOptions = {}) {
    return this.creates.createFolder(orgId, parentId, name, opts)
  }

  /** templateId: the page is a copy of that template (FR-36); the server fills its content. */
  createPage(orgId: string, folderId: string, name: string, opts: CreatePageOptions = {}) {
    return this.creates.createPage(orgId, folderId, name, opts)
  }

  renameFolder(orgId: string, folderId: string, name: string) {
    this.queue.enqueue({ orgId, name: 'kb.RenameFolder', target: folderId, payload: { orgId, folderId, name: name.trim() } satisfies RenameFolderP })
  }

  moveFolder(orgId: string, folderId: string, parentId: string) {
    this.queue.enqueue({ orgId, name: 'kb.MoveFolder', target: folderId, deps: [parentId], payload: { orgId, folderId, parentId } satisfies MoveFolderP })
  }

  renamePage(orgId: string, pageId: string, name: string, opts: { keepalive?: boolean } = {}) {
    this.queue.enqueue({ orgId, name: 'kb.RenamePage', target: pageId, payload: { orgId, pageId, name: name.trim() } satisfies RenamePageP, keepalive: opts.keepalive })
  }

  movePage(orgId: string, pageId: string, folderId: string) {
    this.queue.enqueue({ orgId, name: 'kb.MovePage', target: pageId, deps: [folderId], payload: { orgId, pageId, folderId } satisfies MovePageP })
  }

  setFolderPurpose(orgId: string, folderId: string, purpose: string) {
    this.queue.enqueue({ orgId, name: 'kb.SetFolderPurpose', target: folderId, payload: { orgId, folderId, purpose: purpose.trim() } satisfies PurposeP })
  }

  /** Marks a page as a template, or no longer one (a field: last write wins). */
  setPageTemplate(orgId: string, pageId: string, isTemplate: boolean) {
    this.queue.enqueue({ orgId, name: 'kb.SetPageTemplate', target: pageId, payload: { orgId, pageId, isTemplate } satisfies TemplateP })
  }

  /** Tags an untagged folder or page (a user's commands: agents have their own). */
  setTag(orgId: string, itemKind: ItemKind, itemId: string, tag: Exclude<Tag, ''>) {
    const name = tag === 'ai' ? 'kb.SetUserAITag' : 'kb.SetNonAITag'
    this.queue.enqueue({ orgId, name, target: itemId, payload: { orgId, itemKind, itemId } satisfies TagP })
  }

  removeTag(orgId: string, itemKind: ItemKind, itemId: string) {
    this.queue.enqueue({ orgId, name: 'kb.RemoveTag', target: itemId, payload: { orgId, itemKind, itemId } satisfies TagP })
  }

  retry(commandId: string) {
    this.queue.retry(commandId)
  }

  discard(commandId: string) {
    this.queue.discard(commandId)
  }
}

// One data layer per query client (the app has one; tests make their own).
const layers = new WeakMap<QueryClient, KbData>()

export function kbFor(qc: QueryClient, opts?: KbDataOptions): KbData {
  let k = layers.get(qc)
  if (!k) {
    k = new KbData(qc, opts)
    layers.set(qc, k)
  }
  return k
}
