// The knowledge base in the AD-16 data layer: rows cached once each
// (`folder`, `pageMeta`, `pageContent`), the tree as ids only, and every KB
// write through the one command queue with optimistic changes, rollback,
// failed-create rows and coalesced, base-checked content writes.

import { queryOptions, type QueryClient } from '@tanstack/react-query'
import type { Doc } from '../editor/schema/model'
import { ApiError, command, getPage, getTree, newId, tabId, type FolderJSON, type PageMetaJSON, type SavedJSON, type Tag } from './client'
import { HistoryData } from './history'
import { HTML_BLOCK_TOO_LARGE, ISSUE_CONFLICT, IssuesData } from './issues'
import { LinksData } from './links'
import { MAX_NAME_LENGTH, LIMIT_COPY, nameLength, trimName } from './names'
import { idbOutbox, type Outbox, type OutboxEntry } from './outbox'
import { boundedStorage, CommandQueue, webLocks, type TabLocks, type Transport } from './queue'

// ---- rows and keys ----------------------------------------------------------

/** A row's optimistic state: a create the server has not confirmed, or one it refused. */
type RowState = { pending?: boolean; failed?: string; commandId?: string }

/** Fields a row this tab created does not have until the server answers. */
type Unset = 'createdBy' | 'createdAt' | 'purpose' | 'tag'
type PageUnset = Exclude<Unset, 'purpose'> | 'isTemplate'
export type FolderRow = Omit<FolderJSON, Unset> & Partial<Pick<FolderJSON, Unset>> & RowState
export type PageMetaRow = Omit<PageMetaJSON, PageUnset> & Partial<Pick<PageMetaJSON, PageUnset>> & RowState
/** A page's tree as this tab has it, and the last content_revision the server acknowledged for it. */
export type PageContent = { content: Doc; contentRevision: number }
/** tree(workspace): ids only (AD-16); the rows live under their own keys. */
export type TreeIds = { workspaceId: string; homeFolderId: string; folderIds: string[]; pageIds: string[] }

export const kbKeys = {
  all: (orgId: string) => ['kb', orgId] as const,
  folder: (orgId: string, id: string) => ['kb', orgId, 'folder', id] as const,
  pageMeta: (orgId: string, id: string) => ['kb', orgId, 'pageMeta', id] as const,
  pageContent: (orgId: string, id: string) => ['kb', orgId, 'pageContent', id] as const,
  tree: (orgId: string, wsId: string) => ['kb', orgId, 'tree', wsId] as const,
}

export const EMPTY_DOC: Doc = { schemaVersion: 1, content: [] }

/** Folder or page names: trimmed, 1–50 characters, no "/". */
export function nameProblem(name: string): string | null {
  const t = trimName(name)
  const n = nameLength(name)
  if (n === 0) return 'Give it a name.'
  if (n > MAX_NAME_LENGTH) return LIMIT_COPY.name
  if (t.includes('/')) return 'Names can’t contain “/”.'
  if (/\p{Cc}/u.test(t)) return 'Names can’t contain line breaks or control characters.'
  return null
}

/** The longest folder purpose, in characters. */
export const MAX_PURPOSE = 500

/** A folder purpose: one line of at most 500 characters; empty clears it. */
export function purposeProblem(purpose: string): string | null {
  const t = purpose.normalize('NFC').trim()
  if ([...t].length > MAX_PURPOSE) return `Purpose can be up to ${MAX_PURPOSE} characters.`
  if (/\p{Cc}/u.test(t)) return 'Purpose is one line, without control characters.'
  return null
}

/** UI copy for a refused KB command, keyed by code and reason (Conventions: Copy). */
export function kbErrorCopy(err: { code: string; details?: Record<string, unknown> }): string {
  const reason = err.details?.reason
  switch (err.code) {
    case 'conflict':
      if (reason === 'name_taken') return 'That name is already used here.'
      if (reason === 'cycle') return 'A folder can’t move into itself or a folder inside it.'
      if (reason === 'home') return 'Home can’t be moved or renamed.'
      if (reason === 'tagged') return 'It already has a tag. Remove that tag first.'
      return 'That change conflicts with the knowledge base.'
    case 'validation':
      if (reason === 'name_control') return 'Names can’t contain line breaks or control characters.'
      if (reason === 'purpose_long') return `Purpose can be up to ${MAX_PURPOSE} characters.`
      if (reason === 'purpose_control') return 'Purpose is one line, without control characters.'
      if (typeof reason === 'string' && reason.startsWith('name_')) return 'Names need 1–50 characters and no “/”.'
      if (reason === 'content') return 'This page has content that can’t be saved.'
      if (reason === 'not_template') return 'That page is no longer a template.'
      if (reason === 'template_workspace') return 'Templates can only be used in their own workspace.'
      return 'That change isn’t valid.'
    case 'not_found':
      return 'Not found or no access.'
    case 'forbidden':
      return 'You don’t have access to change this.'
    case 'too_large':
      return reason === 'html_block' ? HTML_BLOCK_TOO_LARGE : 'This page is too large to save.'
    default:
      return 'Couldn’t save. Try again.'
  }
}

/** Plain text of a tree, one block per line: "Copy my text" (no Markdown). */
export function docText(doc: Doc): string {
  const lines: string[] = []
  const inline = (nodes: Doc['content'] | undefined): string =>
    (nodes ?? []).map((n) => {
      if (n.type === 'text') return n.text ?? ''
      if (n.type === 'hardBreak') return '\n'
      if (n.type === 'pageLink' || n.type === 'sectionLink' || n.type === 'issueRef') return String(n.attrs?.text ?? '')
      return inline(n.content)
    }).join('')
  const walk = (nodes: Doc['content'] | undefined) => {
    for (const n of nodes ?? []) {
      const kids = n.content ?? []
      if (n.type === 'image') lines.push(String(n.attrs?.alt ?? ''))
      else if (kids.length && kids.every((k) => k.type === 'text' || k.type === 'hardBreak' || !k.attrs?.id)) lines.push(inline(kids))
      else if (!kids.length && n.type !== 'horizontalRule') lines.push('')
      else walk(kids)
    }
  }
  walk(doc.content)
  return lines.join('\n')
}

// ---- local state (not server rows) ------------------------------------------

/**
 * A content write refused as stale: autosave is paused for the page until
 * Reload. The local tree is sent as KeepAsVersion (AD-17): `kept` is its
 * version number once acknowledged, `latestBy` who saved the newer one,
 * and `keepFailed` set when the server refused to keep it.
 */
export type Stale = { latest: Doc; latestRevision: number; local: Doc; clean?: boolean; baseRevision?: number; kept?: number; latestBy?: string; keepFailed?: boolean; persisting?: boolean }

export type KbEvent =
  | { kind: 'rejected'; orgId: string; id: string; name: string; message: string; create: boolean }
  | { kind: 'created'; orgId: string; id: string; name: string }

// ---- the data layer ---------------------------------------------------------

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

type CreateFolderP = { orgId: string; folderId: string; parentId: string; name: string }
type RenameFolderP = { orgId: string; folderId: string; name: string }
type MoveFolderP = { orgId: string; folderId: string; parentId: string }
/** A page from a template carries templateId and no content: the server copies the template's tree. */
type CreatePageP = { orgId: string; pageId: string; folderId: string; name: string; content?: Doc; templateId?: string }
type RenamePageP = { orgId: string; pageId: string; name: string }
type MovePageP = { orgId: string; pageId: string; folderId: string }
type ContentP = { orgId: string; pageId: string; content: Doc }
type PurposeP = { orgId: string; folderId: string; purpose: string }
type TemplateP = { orgId: string; pageId: string; isTemplate: boolean }
type TagP = { orgId: string; itemKind: 'folder' | 'page'; itemId: string }

export class KbData {
  readonly queue: CommandQueue
  /** Projects and issues share the one queue (AD-16). */
  readonly issues: IssuesData
  /** Links, backlinks and the title index ride the same queue. */
  readonly links: LinksData
  /** Versions: ⌘S, KeepAsVersion and Restore ride the same queue (story 9). */
  readonly history: HistoryData
  /** Per page: the content_revision this tab's tree is based on (last acknowledged). */
  private acked = new Map<string, number>()
  private stale = new Map<string, Stale>()
  private liveReads = new Set<string>()
  private editorSnapshots = new Map<string, () => Doc | undefined>()
  private saveErrors = new Map<string, string>()
  private savedAt = new Map<string, number>()
  /** After Reload: "Your edits were kept as version {n}." until dismissed. */
  private keptNotice = new Map<string, number>()
  private listeners = new Set<() => void>()
  private eventListeners = new Set<(e: KbEvent) => void>()
  private version = 0

  private readonly qc: QueryClient
  private readonly outbox: Outbox
  private userId: string | undefined
  private session = 0
  private clearing: Promise<unknown> | undefined
  /** Newer trees than the held ones, waiting for an open page to take them. */
  private incoming = new Map<string, PageContent>()
  private startRequest = 0
  /** Per tree read in flight: the folders and pages whose create was acknowledged since it started. */
  private treeReads = new Set<{ wsId: string; folderIds: string[]; pageIds: string[] }>()

  constructor(qc: QueryClient, opts: KbDataOptions = {}) {
    this.qc = qc
    this.outbox = opts.outbox ?? idbOutbox()
    this.queue = new CommandQueue({
      transport: opts.transport ?? defaultTransport,
      outbox: this.outbox,
      tabId: opts.tabId ?? tabId,
      locks: opts.locks === null ? undefined : (opts.locks ?? webLocks()),
      retryDelays: opts.retryDelays,
      maxServerRetries: opts.maxServerRetries,
    })
    this.registerHandlers()
    this.history = new HistoryData(qc, this.queue, {
      kept: (kind, orgId, id, saved, content) => (kind === 'page' ? this.keptAs(orgId, id, saved, content) : this.issues.keptAs(orgId, id, saved, content)),
      restored: (kind, orgId, id) => (kind === 'page' ? this.reloadFromServer(orgId, id) : this.issues.reloadFromServer(orgId, id)),
    })
    this.issues = new IssuesData(qc, this.queue, this.outbox, this.history)
    this.links = new LinksData(qc, this.queue)
    this.queue.subscribe(() => this.notify())
    // Back online: waiting commands go now rather than at their next backoff.
    if (typeof window !== 'undefined') window.addEventListener('online', () => this.queue.retryNow())
  }

  // ---- subscriptions ----------------------------------------------------------

  subscribe(fn: () => void) {
    this.listeners.add(fn)
    return () => {
      this.listeners.delete(fn)
    }
  }
  snapshot() {
    return this.version
  }
  private notify() {
    this.version++
    for (const l of this.listeners) l()
  }
  onEvent(fn: (e: KbEvent) => void) {
    this.eventListeners.add(fn)
    return () => {
      this.eventListeners.delete(fn)
    }
  }
  private emit(e: KbEvent) {
    for (const l of this.eventListeners) l(e)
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
        this.acked.clear()
        this.stale.clear()
        this.liveReads.clear()
        this.incoming.clear()
        this.editorSnapshots.clear()
        this.saveErrors.clear()
        this.savedAt.clear()
        this.keptNotice.clear()
        this.history.clear()
        this.issues.clear()
        this.links.clear()
        await switching
      }
      if (this.session !== session) return
      await this.loadConflicts(userId)
      if (this.session !== session) return
      await this.issues.load(userId)
      if (this.session !== session) return
      this.notify()
    }
    return this.queue.start(userId)
  }

  private async loadConflicts(userId: string) {
    const session = this.session
    try {
      await this.queue.waitConflictWrites()
      const conflicts = await boundedStorage(this.outbox.conflicts())
      if (this.session !== session || this.userId !== userId) return
      for (const c of conflicts) {
        if (c.userId !== userId || c.pageId.startsWith(ISSUE_CONFLICT)) continue
        if (this.stale.has(c.pageId)) continue
        if (c.kept) this.keptNotice.set(c.pageId, c.kept)
        else this.stale.set(c.pageId, { latest: c.latest as Doc, latestRevision: c.latestRevision, local: c.local as Doc, ...(c.baseRevision !== undefined ? { baseRevision: c.baseRevision } : {}) })
      }
      this.queue.setExternalStorageError('page-conflicts', false)
    } catch {
      if (this.session === session && this.userId === userId) this.queue.setExternalStorageError('page-conflicts', true)
    }
    this.notify()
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
    this.liveReads.clear()
    this.editorSnapshots.clear()
    const clearing = this.queue.clear(signingOut)
    this.clearing = clearing
    const marked = this.queue.signOutMarked
    this.incoming.clear()
    this.acked.clear()
    this.stale.clear()
    this.saveErrors.clear()
    this.savedAt.clear()
    this.keptNotice.clear()
    this.history.clear()
    this.issues.clear()
    this.links.clear()
    this.notify()
    void clearing.then(() => { if (this.clearing === clearing) this.clearing = undefined })
    try { return await boundedStorage(clearing) } catch {
      this.queue.setExternalStorageError('clearing', true)
      return marked
    }
  }

  // ---- cache helpers ----------------------------------------------------------

  folder(orgId: string, id: string) {
    return this.qc.getQueryData<FolderRow>(kbKeys.folder(orgId, id))
  }
  pageMeta(orgId: string, id: string) {
    return this.qc.getQueryData<PageMetaRow>(kbKeys.pageMeta(orgId, id))
  }
  /**
   * Folder and page rows are kept until removed on purpose (trash, sign-out).
   * Nothing observes most of them (the tree model reads them from the
   * cache), so the default five-minute garbage collection dropped them while
   * the tree's ids stayed: the rail then showed "Home is empty" on the next
   * render, such as opening a project (FEN-162).
   */
  private keepRows(orgId: string) {
    if (this.keptRows.has(orgId)) return
    this.keptRows.add(orgId)
    this.qc.setQueryDefaults([...kbKeys.all(orgId), 'folder'], { gcTime: Infinity })
    this.qc.setQueryDefaults([...kbKeys.all(orgId), 'pageMeta'], { gcTime: Infinity })
  }
  private keptRows = new Set<string>()
  private setFolder(orgId: string, row: FolderRow) {
    this.keepRows(orgId)
    this.qc.setQueryData(kbKeys.folder(orgId, row.id), row)
  }
  private setPageMeta(orgId: string, row: PageMetaRow) {
    this.keepRows(orgId)
    this.qc.setQueryData(kbKeys.pageMeta(orgId, row.id), row)
  }
  private patchFolder(orgId: string, id: string, patch: Partial<FolderRow>) {
    const row = this.folder(orgId, id)
    if (row) this.setFolder(orgId, { ...row, ...patch })
  }
  private patchPage(orgId: string, id: string, patch: Partial<PageMetaRow>) {
    const row = this.pageMeta(orgId, id)
    if (row) this.setPageMeta(orgId, { ...row, ...patch })
  }
  private patchTree(orgId: string, wsId: string, fn: (t: TreeIds) => TreeIds) {
    const key = kbKeys.tree(orgId, wsId)
    const t = this.qc.getQueryData<TreeIds>(key)
    if (t) this.qc.setQueryData(key, fn(t))
  }
  private addId(orgId: string, wsId: string, list: 'folderIds' | 'pageIds', id: string) {
    this.patchTree(orgId, wsId, (t) => (t[list].includes(id) ? t : { ...t, [list]: [...t[list], id] }))
  }
  /** A create was acknowledged: a tree read already in flight may have been answered before it. */
  private createdId(orgId: string, wsId: string, list: 'folderIds' | 'pageIds', id: string) {
    this.addId(orgId, wsId, list, id)
    for (const read of this.treeReads) if (read.wsId === wsId) read[list].push(id)
  }
  private removeId(orgId: string, wsId: string, list: 'folderIds' | 'pageIds', id: string) {
    this.patchTree(orgId, wsId, (t) => ({ ...t, [list]: t[list].filter((x) => x !== id) }))
  }

  /** Whether folder `id` is `ancestor` or inside it, in the cached tree. */
  private within(orgId: string, id: string, ancestor: string) {
    const seen = new Set<string>()
    for (let cur: string | null | undefined = id; cur && !seen.has(cur); cur = this.folder(orgId, cur)?.parentId) {
      if (cur === ancestor) return true
      seen.add(cur)
    }
    return false
  }

  /** After a row changed under the server's word, put back what later queued commands changed. */
  private reapplyFor(target: string) {
    this.queue.reapply((e) => e.target === target)
  }

  // ---- queries ----------------------------------------------------------------

  treeQuery(orgId: string, wsId: string) {
    return queryOptions({
      queryKey: kbKeys.tree(orgId, wsId),
      queryFn: async ({ signal }): Promise<TreeIds> => {
        const created = { wsId, folderIds: [] as string[], pageIds: [] as string[] }
        this.treeReads.add(created)
        const t = await getTree(orgId, wsId, signal).finally(() => this.treeReads.delete(created))
        for (const f of t.folders) this.setFolder(orgId, f)
        for (const p of t.pages) this.setPageMeta(orgId, p)
        const ids: TreeIds = {
          workspaceId: t.workspaceId,
          homeFolderId: t.homeFolderId,
          // With what this tab created while the read was under way: the answer
          // may predate it, and this tab's own events never read the tree again.
          // Dropping the row would close its rename field (FEN-219).
          folderIds: [...new Set([...t.folders.map((f) => f.id), ...created.folderIds])],
          pageIds: [...new Set([...t.pages.map((p) => p.id), ...created.pageIds])],
        }
        // The server's ids plus what queued commands add (creates not yet confirmed).
        this.qc.setQueryData(kbKeys.tree(orgId, wsId), ids)
        // Not a page in conflict: re-running it would rebuild its stale notice
        // and lose a failed or finished "keep as version" (FEN-133).
        this.queue.reapply((e) => e.orgId === orgId && e.name !== 'kb.UpdatePageContent')
        return this.qc.getQueryData<TreeIds>(kbKeys.tree(orgId, wsId)) ?? ids
      },
      staleTime: 30_000,
    })
  }

  pageQuery(orgId: string, pageId: string) {
    return queryOptions({
      queryKey: kbKeys.pageContent(orgId, pageId),
      queryFn: async ({ signal }): Promise<PageContent> => {
        // Stored, unsent edits must be known before the editor starts from the server's tree.
        await Promise.race([this.queue.loaded, new Promise((r) => setTimeout(r, 3000))])
        const pending = this.pendingContent(pageId)
        const created = this.queue.find((e) => e.target === pageId && !!e.create)
        if (created) {
          const p = created.payload as CreatePageP
          // Not on the server yet: the optimistic create is the page. A copy of
          // a template has no content here: wait for the server's copy.
          if (!p.templateId) return { content: pending ?? p.content ?? EMPTY_DOC, contentRevision: this.acked.get(pageId) ?? 0 }
          await this.createSettled(created.commandId)
        }
        const { content, ...meta } = await getPage(orgId, pageId, signal)
        const live = this.liveReads.delete(pageId)
        this.setPageMeta(orgId, { ...meta })
        this.queue.reapply((e) => e.target === pageId && e.name !== 'kb.UpdatePageContent')
        const held = this.qc.getQueryData<PageContent>(kbKeys.pageContent(orgId, pageId))
        const base = this.acked.get(pageId)
        const stale = this.stale.get(pageId)
        if (stale) {
          this.incoming.delete(pageId)
          if (meta.contentRevision > stale.latestRevision) {
            this.stale.set(pageId, { ...stale, latest: content as Doc, latestRevision: meta.contentRevision })
            this.notify()
          }
          return held ?? { content: stale.local, contentRevision: stale.baseRevision ?? 0 }
        }
        // A write could have been queued or acknowledged during the read.
        const local = this.pendingContent(pageId)
        if (local) return { content: local, contentRevision: base ?? meta.contentRevision }
        if (held && base !== undefined && meta.contentRevision < base) return held
        if (held && base !== undefined && meta.contentRevision > base && live && this.editorSnapshots.has(pageId)) {
          this.incoming.delete(pageId)
          this.stale.set(pageId, { latest: content as Doc, latestRevision: meta.contentRevision, baseRevision: base, local: held.content, clean: true })
          const draft = this.editorSnapshots.get(pageId)?.()
          if (draft) this.updateStaleContent(orgId, pageId, draft)
          this.notify()
          return held
        }
        const next = { content: content as Doc, contentRevision: meta.contentRevision }
        // An open editor still builds on the held tree: moving `acked` under it
        // would let its next save replace the newer one unnoticed.
        if (held && base !== undefined && meta.contentRevision > base && this.editorSnapshots.has(pageId)) {
          this.incoming.set(pageId, next)
          this.notify()
          return held
        }
        this.incoming.delete(pageId)
        if (!this.stale.has(pageId)) this.acked.set(pageId, meta.contentRevision)
        return next
      },
      staleTime: Infinity,
      retry: (n, err) => !(err instanceof ApiError && err.status > 0 && err.status < 500) && n < 1,
    })
  }

  /** A newer tree than the one held, waiting to be taken. */
  incomingOf(pageId: string) {
    return this.incoming.get(pageId)
  }

  /**
   * Takes the newer tree: the caller rebuilds its editor from it. Not while
   * this tab has writes of its own waiting: those meet the stale notice.
   */
  adoptIncoming(orgId: string, pageId: string): boolean {
    const next = this.incoming.get(pageId)
    if (!next || this.stale.has(pageId) || this.pendingContent(pageId)) return false
    if (next.contentRevision <= (this.acked.get(pageId) ?? 0)) return false
    this.incoming.delete(pageId)
    this.acked.set(pageId, next.contentRevision)
    this.qc.setQueryData<PageContent>(kbKeys.pageContent(orgId, pageId), next)
    this.notify()
    return true
  }

  /** Resolves once the queued create is acknowledged; a refused (failed) create throws its error. */
  private createSettled(commandId: string): Promise<void> {
    return new Promise((resolve, reject) => {
      const check = () => {
        const e = this.queue.find((x) => x.commandId === commandId)
        if (!e) return true
        if (e.state !== 'failed') return false
        const err = e.error ?? { code: 'unavailable', message: 'failed' }
        reject(new ApiError(400, err.code, err.message, err.details))
        return true
      }
      if (check()) return resolve()
      const stop = this.queue.subscribe(() => {
        if (check()) {
          stop()
          resolve()
        }
      })
    })
  }

  private pendingContent(pageId: string): Doc | undefined {
    let last: Doc | undefined
    for (const e of this.queue.entries()) if (e.name === 'kb.UpdatePageContent' && e.target === pageId) last = (e.payload as ContentP).content
    return last
  }

  /** Keep a live read from replacing a tree that is already open. */
  markLiveRead(id: string) {
    if (this.editorSnapshots.has(id)) this.liveReads.add(id)
  }

  registerEditorSnapshot(pageId: string, read: () => Doc | undefined) {
    this.editorSnapshots.set(pageId, read)
    return () => {
      if (this.editorSnapshots.get(pageId) !== read) return
      this.editorSnapshots.delete(pageId)
      this.liveReads.delete(pageId)
    }
  }

  updateStaleContent(orgId: string, pageId: string, content: Doc) {
    const stale = this.stale.get(pageId)
    if (!stale || !stale.clean && JSON.stringify(stale.local) === JSON.stringify(content)) return
    const payload = { orgId, pageId, content }
    if (!this.queue.updateConflict('kb.UpdatePageContent', pageId, payload) &&
      !this.queue.restoreConflict({ orgId, name: 'kb.UpdatePageContent', target: pageId, payload, baseHint: stale.baseRevision }, stale.latest, stale.latestRevision)) return
    this.stale.set(pageId, { ...stale, local: content, clean: false, kept: undefined })
    this.notify()
  }

  // ---- page state -------------------------------------------------------------

  staleOf(pageId: string) {
    return this.stale.get(pageId)
  }
  keepStale(orgId: string, pageId: string) {
    const stale = this.stale.get(pageId)
    const base = stale?.baseRevision ?? this.queue.find((e) => e.name === 'kb.UpdatePageContent' && e.target === pageId && e.state === 'conflict')?.baseHint
    if (!stale || base === undefined) return false
    if (this.queue.find((e) => e.target === `keep:${pageId}` && e.state !== 'failed' && JSON.stringify(e.payload.content) === JSON.stringify(stale.local))) return true
    this.stale.set(pageId, { ...stale, keepFailed: false })
    this.history.keepAsVersion(orgId, 'page', pageId, base, stale.local)
    return true
  }
  saveErrorOf(pageId: string) {
    return this.saveErrors.get(pageId)
  }
  savedAtOf(pageId: string) {
    return this.savedAt.get(pageId)
  }
  /** Whether a content or create write for the page is still with the queue. */
  savingOf(pageId: string) {
    return this.queue.entries().some((e) => e.target === pageId && e.state !== 'failed')
  }

  /** The version number this tab's kept edits got, shown after Reload until dismissed. */
  keptNoticeOf(pageId: string) {
    return this.keptNotice.get(pageId)
  }
  dismissKept(pageId: string) {
    void this.queue.trackConflictWrite(() => this.outbox.deleteConflict(pageId)).catch(() => undefined)
    if (this.keptNotice.delete(pageId)) this.notify()
  }

  /** KeepAsVersion answered: the kept version (or a refusal) for the stale page. */
  keptAs(orgId: string, pageId: string, saved: SavedJSON | undefined, keptContent: Doc) {
    const s = this.stale.get(pageId)
    if (s && JSON.stringify(s.local) !== JSON.stringify(keptContent)) {
      this.stale.set(pageId, { ...s, kept: undefined, latestBy: saved?.latestBy })
      this.notify()
      return
    }
    if (saved) {
      // The edits are safe in a version: the stored conflict now only remembers its number, until dismissed.
      const n = saved.version.number
      const userId = this.userId ?? ''
      void this.queue.trackConflictWrite(() => this.outbox.putConflict({ pageId, orgId, userId, latest: null, latestRevision: s?.latestRevision ?? 0, local: null, kept: n })).catch(() => undefined)
      if (s) this.stale.set(pageId, { ...s, kept: n, latestBy: saved.latestBy, keepFailed: false })
      else this.keptNotice.set(pageId, n)
    } else if (s) {
      this.stale.set(pageId, { ...s, keepFailed: true })
    }
    this.notify()
  }

  /** Reads the page again from the server (after a restore): the tree, the counters and the row. */
  async reloadFromServer(orgId: string, pageId: string) {
    const { content, ...meta } = await getPage(orgId, pageId)
    this.setPageMeta(orgId, { ...meta })
    this.acked.set(pageId, meta.contentRevision)
    this.incoming.delete(pageId)
    this.stale.delete(pageId)
    this.saveErrors.delete(pageId)
    this.qc.setQueryData<PageContent>(kbKeys.pageContent(orgId, pageId), { content: content as Doc, contentRevision: meta.contentRevision })
    this.notify()
  }

  /** Reload after a stale write: the latest tree replaces this tab's, and autosave resumes. */
  reloadStale(orgId: string, pageId: string) {
    const s = this.stale.get(pageId)
    if (!s || s.persisting || this.queue.storageFailed) return
    this.queue.resolveConflict('kb.UpdatePageContent', pageId)
    this.stale.delete(pageId)
    // A kept version stays recorded until its notice is dismissed.
    if (s.kept) this.keptNotice.set(pageId, s.kept)
    else void this.queue.trackConflictWrite(() => this.outbox.deleteConflict(pageId)).catch(() => undefined)
    this.saveErrors.delete(pageId)
    this.acked.set(pageId, s.latestRevision)
    this.incoming.delete(pageId)
    this.qc.setQueryData<PageContent>(kbKeys.pageContent(orgId, pageId), { content: s.latest, contentRevision: s.latestRevision })
    this.notify()
  }

  // ---- actions ----------------------------------------------------------------

  /**
   * autoName: the name is a default ("New folder", "Untitled"): if another
   * tab took it first, the next free one ("New folder 2") is tried.
   */
  createFolder(orgId: string, parentId: string, name: string, opts: { autoName?: boolean; folderId?: string } = {}) {
    const folderId = opts.folderId ?? newId()
    this.queue.enqueue({
      orgId,
      name: 'kb.CreateFolder',
      target: folderId,
      deps: [parentId],
      create: true,
      meta: opts.autoName ? { autoName: true } : undefined,
      payload: { orgId, folderId, parentId, name: name.trim() } satisfies CreateFolderP,
    })
    return folderId
  }

  /** templateId: the page is a copy of that template (FR-36); the server fills its content. */
  createPage(orgId: string, folderId: string, name: string, opts: { content?: Doc; autoName?: boolean; pageId?: string; templateId?: string } = {}) {
    const pageId = opts.pageId ?? newId()
    const payload: CreatePageP = opts.templateId
      ? { orgId, pageId, folderId, name: name.trim(), templateId: opts.templateId }
      : { orgId, pageId, folderId, name: name.trim(), content: opts.content ?? EMPTY_DOC }
    this.queue.enqueue({
      orgId,
      name: 'kb.CreatePage',
      target: pageId,
      // Waits on the template only while the template's own create is queued: a failed
      // command on an existing template must neither block nor discard the copy.
      deps: opts.templateId && this.queue.find((e) => e.target === opts.templateId && !!e.create) ? [folderId, opts.templateId] : [folderId],
      create: true,
      meta: opts.autoName ? { autoName: true } : undefined,
      payload,
    })
    return pageId
  }

  /** A default name taken by another tab: retry the create with the next one. */
  private renamedCreate(e: OutboxEntry, err: ApiError): boolean {
    const n = e.meta?.renames ?? 0
    if (!e.meta?.autoName || err.code !== 'conflict' || err.details?.reason !== 'name_taken' || n >= 20) return false
    const p = e.payload as { name: string; orgId: string; folderId?: string; pageId?: string }
    const m = /^(.*) (\d+)$/.exec(p.name)
    const name = m ? `${m[1]} ${Number(m[2]) + 1}` : `${p.name} 2`
    if (e.name === 'kb.CreateFolder') this.patchFolder(p.orgId, (e.payload as CreateFolderP).folderId, { name })
    else this.patchPage(p.orgId, (e.payload as CreatePageP).pageId, { name })
    this.queue.resend(e.commandId, { ...e.payload, name }, { ...e.meta, renames: n + 1 })
    return true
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
  setTag(orgId: string, itemKind: 'folder' | 'page', itemId: string, tag: Exclude<Tag, ''>) {
    const name = tag === 'ai' ? 'kb.SetUserAITag' : 'kb.SetNonAITag'
    this.queue.enqueue({ orgId, name, target: itemId, payload: { orgId, itemKind, itemId } satisfies TagP })
  }

  removeTag(orgId: string, itemKind: 'folder' | 'page', itemId: string) {
    this.queue.enqueue({ orgId, name: 'kb.RemoveTag', target: itemId, payload: { orgId, itemKind, itemId } satisfies TagP })
  }

  /** Autosave: one content write per page in the queue at a time, merged into the newest tree. */
  updateContent(orgId: string, pageId: string, content: Doc, opts: { keepalive?: boolean } = {}) {
    if (this.stale.has(pageId)) return
    this.saveErrors.delete(pageId)
    const earlier = [...this.queue.entries()].reverse().find((e) => e.name === 'kb.UpdatePageContent' && e.target === pageId)
    this.queue.enqueue({
      orgId,
      name: 'kb.UpdatePageContent',
      target: pageId,
      coalesce: `content:${pageId}`,
      baseHint: this.acked.get(pageId) ?? earlier?.baseHint ?? 0,
      payload: { orgId, pageId, content } satisfies ContentP,
      keepalive: opts.keepalive,
    })
  }

  retry(commandId: string) {
    this.queue.retry(commandId)
  }

  discard(commandId: string) {
    this.queue.discard(commandId)
  }

  // ---- handlers ---------------------------------------------------------------

  private rejectedEvent(e: OutboxEntry, err: ApiError, id: string, name: string) {
    this.emit({ kind: 'rejected', orgId: e.orgId, id, name, message: kbErrorCopy(err), create: !!e.create })
  }

  /** A content write (or create) was acknowledged at rev: later queued writes to the page build on it. */
  private contentAcked(pageId: string, rev: number) {
    this.acked.set(pageId, rev)
    const waiting = this.incoming.get(pageId)
    if (waiting && waiting.contentRevision <= rev) this.incoming.delete(pageId)
    for (const q of this.queue.entries()) {
      if (q.name === 'kb.UpdatePageContent' && q.target === pageId && !q.sent) this.queue.update(q, { baseHint: rev })
    }
  }

  private registerHandlers() {
    const q = this.queue

    q.register('kb.CreateFolder', {
      apply: (e) => {
        const p = e.payload as CreateFolderP
        const parent = this.folder(p.orgId, p.parentId)
        const row = this.folder(p.orgId, p.folderId)
        const ws = parent?.workspaceId ?? row?.workspaceId
        if (!ws) return undefined
        this.setFolder(p.orgId, {
          ...(row ?? { id: p.folderId, workspaceId: ws, parentId: p.parentId, name: p.name, isHome: false, revision: 0, updatedAt: new Date().toISOString() }),
          pending: e.state !== 'failed',
          failed: e.state === 'failed' ? kbErrorCopy(e.error ?? { code: 'unavailable' }) : undefined,
          commandId: e.commandId,
        })
        this.addId(p.orgId, ws, 'folderIds', p.folderId)
        return undefined
      },
      acked: (e, res) => {
        const f = res as FolderJSON
        this.setFolder(e.orgId, { ...f })
        this.createdId(e.orgId, f.workspaceId, 'folderIds', f.id)
        this.reapplyFor(f.id)
        this.emit({ kind: 'created', orgId: e.orgId, id: f.id, name: f.name })
      },
      rejected: (e, err) => {
        if (this.renamedCreate(e, err)) return
        const p = e.payload as CreateFolderP
        this.patchFolder(p.orgId, p.folderId, { pending: false, failed: kbErrorCopy(err), commandId: e.commandId })
        this.rejectedEvent(e, err, p.folderId, p.name)
      },
      discarded: (e) => {
        const p = e.payload as CreateFolderP
        const row = this.folder(p.orgId, p.folderId)
        if (row) this.removeId(p.orgId, row.workspaceId, 'folderIds', p.folderId)
        this.qc.removeQueries({ queryKey: kbKeys.folder(p.orgId, p.folderId), exact: true })
      },
    })

    q.register('kb.CreatePage', {
      apply: (e) => {
        const p = e.payload as CreatePageP
        const folder = this.folder(p.orgId, p.folderId)
        const row = this.pageMeta(p.orgId, p.pageId)
        const ws = folder?.workspaceId ?? row?.workspaceId
        if (!ws) return undefined
        const now = new Date().toISOString()
        this.setPageMeta(p.orgId, {
          ...(row ?? { id: p.pageId, workspaceId: ws, folderId: p.folderId, name: p.name, revision: 0, contentRevision: 0, updatedAt: now }),
          pending: e.state !== 'failed',
          failed: e.state === 'failed' ? kbErrorCopy(e.error ?? { code: 'unavailable' }) : undefined,
          commandId: e.commandId,
        })
        const key = kbKeys.pageContent(p.orgId, p.pageId)
        // A template's copy has no content until the server makes it.
        if (!p.templateId && !this.qc.getQueryData(key)) this.qc.setQueryData<PageContent>(key, { content: p.content ?? EMPTY_DOC, contentRevision: 0 })
        this.addId(p.orgId, ws, 'pageIds', p.pageId)
        return undefined
      },
      acked: (e, res) => {
        const m = res as PageMetaJSON
        this.setPageMeta(e.orgId, { ...m })
        this.createdId(e.orgId, m.workspaceId, 'pageIds', m.id)
        this.contentAcked(m.id, m.contentRevision)
        const key = kbKeys.pageContent(e.orgId, m.id)
        const c = this.qc.getQueryData<PageContent>(key)
        if ((e.payload as CreatePageP).templateId) {
          // The copy's tree is the server's: read it (a read already waiting for this ack goes on by itself).
          void this.qc.invalidateQueries({ queryKey: key, exact: true }, { cancelRefetch: false })
        } else if (c) this.qc.setQueryData<PageContent>(key, { ...c, contentRevision: m.contentRevision })
        this.savedAt.set(m.id, Date.now())
        this.reapplyFor(m.id)
        this.emit({ kind: 'created', orgId: e.orgId, id: m.id, name: m.name })
      },
      rejected: (e, err) => {
        if (this.renamedCreate(e, err)) return
        const p = e.payload as CreatePageP
        this.patchPage(p.orgId, p.pageId, { pending: false, failed: kbErrorCopy(err), commandId: e.commandId })
        this.rejectedEvent(e, err, p.pageId, p.name)
      },
      discarded: (e) => {
        const p = e.payload as CreatePageP
        const row = this.pageMeta(p.orgId, p.pageId)
        if (row) this.removeId(p.orgId, row.workspaceId, 'pageIds', p.pageId)
        this.qc.removeQueries({ queryKey: kbKeys.pageMeta(p.orgId, p.pageId), exact: true })
        this.qc.removeQueries({ queryKey: kbKeys.pageContent(p.orgId, p.pageId), exact: true })
      },
    })

    // Field commands: the row changes at once; a refusal puts back what it replaced.
    const field = <P extends { orgId: string }>(
      name: string,
      opts: {
        id: (p: P) => string
        kind: 'folder' | 'page' | ((p: P) => 'folder' | 'page')
        read: (row: FolderRow & PageMetaRow) => Record<string, unknown>
        write: (p: P) => Record<string, unknown>
        allowed?: (p: P) => boolean
        label: (p: P) => string
      },
    ) => {
      const kindOf = (p: P) => (typeof opts.kind === 'function' ? opts.kind(p) : opts.kind)
      const get = (p: P, id: string) => (kindOf(p) === 'folder' ? this.folder(p.orgId, id) : this.pageMeta(p.orgId, id)) as (FolderRow & PageMetaRow) | undefined
      const patch = (p: P, id: string, v: Record<string, unknown>) =>
        kindOf(p) === 'folder' ? this.patchFolder(p.orgId, id, v) : this.patchPage(p.orgId, id, v)
      q.register(name, {
        apply: (e) => {
          const p = e.payload as P
          const row = get(p, opts.id(p))
          if (!row || (opts.allowed && !opts.allowed(p))) return undefined
          const prev = opts.read(row)
          patch(p, opts.id(p), opts.write(p))
          return prev
        },
        acked: (e, res) => {
          const row = res as FolderJSON & PageMetaJSON
          const p = e.payload as P
          const cur = get(p, row.id)
          if (kindOf(p) === 'folder') this.setFolder(e.orgId, { ...cur, ...(row as FolderJSON), pending: false, failed: undefined })
          else this.setPageMeta(e.orgId, { ...cur, ...(row as PageMetaJSON), pending: false, failed: undefined })
          this.reapplyFor(row.id)
        },
        rejected: (e, err) => {
          const p = e.payload as P
          const id = opts.id(p)
          if (e.prev && typeof e.prev === 'object') {
            patch(p, id, e.prev as Record<string, unknown>)
            // Later changes of the same field replaced this one's optimistic value: they now roll back to what it replaced.
            for (const x of q.entries()) if (x.name === e.name && x.target === e.target) q.update(x, { prev: e.prev })
          }
          this.reapplyFor(id)
          // Tagged elsewhere since the tree loaded: fetch it, so the tag to remove shows.
          if (err.details?.reason === 'tagged') void this.qc.invalidateQueries({ queryKey: [...kbKeys.all(p.orgId), 'tree'] })
          this.rejectedEvent(e, err, id, get(p, id)?.name ?? opts.label(p))
        },
        // A failed change the user discards: put back what it replaced.
        discarded: (e) => {
          const p = e.payload as P
          if (e.prev && typeof e.prev === 'object') patch(p, opts.id(p), e.prev as Record<string, unknown>)
          this.reapplyFor(opts.id(p))
        },
      })
    }

    field<RenameFolderP>('kb.RenameFolder', {
      kind: 'folder',
      id: (p) => p.folderId,
      read: (r) => ({ name: r.name }),
      write: (p) => ({ name: p.name }),
      label: (p) => p.name,
    })
    field<MoveFolderP>('kb.MoveFolder', {
      kind: 'folder',
      id: (p) => p.folderId,
      read: (r) => ({ parentId: r.parentId }),
      write: (p) => ({ parentId: p.parentId }),
      // A move into itself or below would make a cycle: shown unchanged until the server answers.
      allowed: (p) => !this.within(p.orgId, p.parentId, p.folderId),
      label: () => 'folder',
    })
    field<RenamePageP>('kb.RenamePage', {
      kind: 'page',
      id: (p) => p.pageId,
      read: (r) => ({ name: r.name }),
      write: (p) => ({ name: p.name }),
      label: (p) => p.name,
    })
    field<MovePageP>('kb.MovePage', {
      kind: 'page',
      id: (p) => p.pageId,
      read: (r) => ({ folderId: r.folderId }),
      write: (p) => ({ folderId: p.folderId }),
      label: () => 'page',
    })
    field<PurposeP>('kb.SetFolderPurpose', {
      kind: 'folder',
      id: (p) => p.folderId,
      read: (r) => ({ purpose: r.purpose ?? '' }),
      write: (p) => ({ purpose: p.purpose }),
      label: () => 'folder',
    })
    field<TemplateP>('kb.SetPageTemplate', {
      kind: 'page',
      id: (p) => p.pageId,
      read: (r) => ({ isTemplate: r.isTemplate ?? false }),
      write: (p) => ({ isTemplate: p.isTemplate }),
      label: () => 'page',
    })
    for (const [name, tag] of [
      ['kb.SetUserAITag', 'ai'],
      ['kb.SetNonAITag', 'non_ai'],
      ['kb.RemoveTag', ''],
    ] as const) {
      field<TagP>(name, {
        kind: (p) => p.itemKind,
        id: (p) => p.itemId,
        read: (r) => ({ tag: r.tag ?? '' }),
        write: () => ({ tag }),
        label: (p) => p.itemKind,
      })
    }

    q.register('kb.UpdatePageContent', {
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
        const c = this.qc.getQueryData<PageContent>(key)
        this.qc.setQueryData<PageContent>(key, { content: p.content, contentRevision: c?.contentRevision ?? e.baseHint ?? 0 })
        return undefined
      },
      acked: (e, res) => {
        const m = res as PageMetaJSON
        this.contentAcked(m.id, m.contentRevision)
        const key = kbKeys.pageContent(e.orgId, m.id)
        const c = this.qc.getQueryData<PageContent>(key)
        if (c) this.qc.setQueryData<PageContent>(key, { ...c, contentRevision: m.contentRevision })
        const cur = this.pageMeta(e.orgId, m.id)
        this.setPageMeta(e.orgId, { ...cur, ...m, pending: false, failed: undefined })
        this.reapplyFor(m.id)
        this.savedAt.set(m.id, Date.now())
      },
      rejected: async (e, err, isCurrent) => {
        const p = e.payload as ContentP
        const sent = (e.sent ?? e.payload) as ContentP
        if (err.code === 'stale_revision') {
          // The server already treats a retry of this tab's own tree as saved;
          // a stale answer means someone else's newer tree. Autosave pauses:
          // nothing newer is ever written over.
          const latest = (err.details?.content as Doc | undefined) ?? EMPTY_DOC
          const latestRevision = Number(err.details?.contentRevision ?? 0)
          const base = e.baseHint ?? this.acked.get(p.pageId)
          let local = this.editorSnapshots.get(p.pageId)?.() ?? (e.error?.code === 'stale_revision' ? p.content : this.pendingContent(p.pageId)) ?? sent.content
          q.retainConflict(e, err, { ...p, content: local })
          this.stale.set(p.pageId, { latest, latestRevision, local, persisting: true })
          this.notify()
          while (true) {
            await q.trackConflictWrite(() => this.outbox.putConflict({ pageId: p.pageId, orgId: p.orgId, userId: e.userId, latest, latestRevision, local, baseRevision: base }))
            if (!isCurrent()) return
            const newest = this.editorSnapshots.get(p.pageId)?.() ?? (e.payload as ContentP).content
            if (JSON.stringify(newest) === JSON.stringify(local)) break
            local = newest
            q.updateConflict('kb.UpdatePageContent', p.pageId, { ...p, content: local })
            this.stale.set(p.pageId, { latest, latestRevision, local, persisting: true })
          }
          this.stale.set(p.pageId, { latest, latestRevision, local, ...(base !== undefined ? { baseRevision: base } : {}) })
          q.drop((x) => x.name === 'kb.UpdatePageContent' && x.target === p.pageId)
          // The edits are kept as a version before anything else (AD-17); a
          // replayed write found stale at startup takes the same path (AD-16).
          // The base is the revision this tab's tree builds on; never guessed.
          if (base === undefined) this.stale.set(p.pageId, { latest, latestRevision, local, keepFailed: true })
          else this.history.keepAsVersion(p.orgId, 'page', p.pageId, base, local)
          // Kept until resolved, so the notice comes back after a reload.
          this.notify()
          return
        }
        this.saveErrors.set(p.pageId, kbErrorCopy(err))
        this.notify()
      },
    })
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
