// Creating folders and pages: the row shows at once, and a refused create
// stays as a failed row that offers Retry or Discard.

import type { QueryClient } from '@tanstack/react-query'
import type { Doc } from '../editor/schema/model'
import { newId, type ApiError, type FolderJSON, type PageWrittenJSON } from './client'
import { kbErrorCopy } from './kbErrors'
import { EMPTY_DOC, kbKeys, type KbEvent, type PageContent } from './kbRows'
import type { KbTree } from './kbTree'
import type { OutboxEntry } from './outbox'
import type { PageDrafts } from './pageDrafts'
import type { CommandHandler, CommandQueue } from './queue'
import type { Signals } from './signals'

type CreateFolderP = { orgId: string; folderId: string; parentId: string; name: string }
/** A page from a template carries templateId and no content: the server copies the template's tree. */
export type CreatePageP = { orgId: string; pageId: string; folderId: string; name: string; content?: Doc; templateId?: string }

export type CreateFolderOptions = { autoName?: boolean; folderId?: string }
export type CreatePageOptions = { content?: Doc; autoName?: boolean; pageId?: string; templateId?: string }

type Deps = { qc: QueryClient; queue: CommandQueue; tree: KbTree; drafts: PageDrafts; signals: Signals<KbEvent> }

export class KbCreates {
  private readonly deps: Deps

  constructor(deps: Deps) {
    this.deps = deps
  }

  createFolder(orgId: string, parentId: string, name: string, opts: CreateFolderOptions) {
    const folderId = opts.folderId ?? newId()
    this.deps.queue.enqueue({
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

  createPage(orgId: string, folderId: string, name: string, opts: CreatePageOptions) {
    const { queue } = this.deps
    const pageId = opts.pageId ?? newId()
    const payload: CreatePageP = opts.templateId
      ? { orgId, pageId, folderId, name: name.trim(), templateId: opts.templateId }
      : { orgId, pageId, folderId, name: name.trim(), content: opts.content ?? EMPTY_DOC }
    queue.enqueue({
      orgId,
      name: 'kb.CreatePage',
      target: pageId,
      // Waits on the template only while the template's own create is queued: a failed
      // command on an existing template must neither block nor discard the copy.
      deps: opts.templateId && queue.find((e) => e.target === opts.templateId && !!e.create) ? [folderId, opts.templateId] : [folderId],
      create: true,
      meta: opts.autoName ? { autoName: true } : undefined,
      payload,
    })
    return pageId
  }

  register() {
    this.deps.queue.register('kb.CreateFolder', this.folderHandler())
    this.deps.queue.register('kb.CreatePage', this.pageHandler())
  }

  private folderHandler(): CommandHandler {
    const { qc, tree, signals } = this.deps
    return {
      apply: (e) => {
        const p = e.payload as CreateFolderP
        const parent = tree.folder(p.orgId, p.parentId)
        const row = tree.folder(p.orgId, p.folderId)
        const ws = parent?.workspaceId ?? row?.workspaceId
        if (!ws) return undefined
        tree.setFolder(p.orgId, {
          ...(row ?? { id: p.folderId, workspaceId: ws, parentId: p.parentId, name: p.name, isHome: false, revision: 0, updatedAt: new Date().toISOString() }),
          ...unconfirmed(e),
        })
        tree.addId(p.orgId, ws, 'folderIds', p.folderId)
        return undefined
      },
      acked: (e, res) => {
        const f = res as FolderJSON
        tree.setFolder(e.orgId, { ...f })
        tree.createdId(e.orgId, f.workspaceId, 'folderIds', f.id)
        tree.reapplyFor(f.id)
        signals.emit({ kind: 'created', orgId: e.orgId, id: f.id, name: f.name })
      },
      rejected: (e, err) => {
        if (this.renamed(e, err)) return
        const p = e.payload as CreateFolderP
        tree.patchFolder(p.orgId, p.folderId, { pending: false, failed: kbErrorCopy(err), commandId: e.commandId })
        signals.emit({ kind: 'rejected', orgId: e.orgId, id: p.folderId, name: p.name, message: kbErrorCopy(err), create: !!e.create })
      },
      discarded: (e) => {
        const p = e.payload as CreateFolderP
        const row = tree.folder(p.orgId, p.folderId)
        if (row) tree.removeId(p.orgId, row.workspaceId, 'folderIds', p.folderId)
        qc.removeQueries({ queryKey: kbKeys.folder(p.orgId, p.folderId), exact: true })
      },
    }
  }

  private pageHandler(): CommandHandler {
    const { qc, tree, drafts, signals } = this.deps
    return {
      apply: (e) => {
        const p = e.payload as CreatePageP
        const folder = tree.folder(p.orgId, p.folderId)
        const row = tree.pageMeta(p.orgId, p.pageId)
        const ws = folder?.workspaceId ?? row?.workspaceId
        if (!ws) return undefined
        tree.setPageMeta(p.orgId, {
          ...(row ?? { id: p.pageId, workspaceId: ws, folderId: p.folderId, name: p.name, revision: 0, contentRevision: 0, updatedAt: new Date().toISOString() }),
          ...unconfirmed(e),
        })
        const key = kbKeys.pageContent(p.orgId, p.pageId)
        // A template's copy has no content until the server makes it.
        if (!p.templateId && !qc.getQueryData(key)) qc.setQueryData<PageContent>(key, { content: p.content ?? EMPTY_DOC, contentRevision: 0 })
        tree.addId(p.orgId, ws, 'pageIds', p.pageId)
        return undefined
      },
      acked: (e, res) => {
        const m = res as PageWrittenJSON
        tree.setPageMeta(e.orgId, { ...m })
        tree.createdId(e.orgId, m.workspaceId, 'pageIds', m.id)
        drafts.contentAcked(m.id, m.contentRevision)
        const key = kbKeys.pageContent(e.orgId, m.id)
        const c = qc.getQueryData<PageContent>(key)
        if ((e.payload as CreatePageP).templateId) {
          // The copy's tree is the server's: read it (a read already waiting for this ack goes on by itself).
          void qc.invalidateQueries({ queryKey: key, exact: true }, { cancelRefetch: false })
        } else if (c) {
          qc.setQueryData<PageContent>(key, { ...c, contentRevision: m.contentRevision })
          // Who tagged the folder it is in only comes with a read of the page.
          if (m.effectiveTag === 'ai') void qc.invalidateQueries({ queryKey: key, exact: true }, { cancelRefetch: false })
        }
        drafts.noteSaved(m.id)
        tree.reapplyFor(m.id)
        signals.emit({ kind: 'created', orgId: e.orgId, id: m.id, name: m.name })
      },
      rejected: (e, err) => {
        if (this.renamed(e, err)) return
        const p = e.payload as CreatePageP
        tree.patchPage(p.orgId, p.pageId, { pending: false, failed: kbErrorCopy(err), commandId: e.commandId })
        signals.emit({ kind: 'rejected', orgId: e.orgId, id: p.pageId, name: p.name, message: kbErrorCopy(err), create: !!e.create })
      },
      discarded: (e) => {
        const p = e.payload as CreatePageP
        const row = tree.pageMeta(p.orgId, p.pageId)
        if (row) tree.removeId(p.orgId, row.workspaceId, 'pageIds', p.pageId)
        qc.removeQueries({ queryKey: kbKeys.pageMeta(p.orgId, p.pageId), exact: true })
        qc.removeQueries({ queryKey: kbKeys.pageContent(p.orgId, p.pageId), exact: true })
      },
    }
  }

  /** A default name taken by another tab: retry the create with the next one. */
  private renamed(e: OutboxEntry, err: ApiError): boolean {
    const { queue, tree } = this.deps
    const n = e.meta?.renames ?? 0
    if (!e.meta?.autoName || err.code !== 'conflict' || err.details?.reason !== 'name_taken' || n >= 20) return false
    const p = e.payload as { name: string; orgId: string }
    const m = /^(.*) (\d+)$/.exec(p.name)
    const name = m ? `${m[1]} ${Number(m[2]) + 1}` : `${p.name} 2`
    if (e.name === 'kb.CreateFolder') tree.patchFolder(p.orgId, (e.payload as CreateFolderP).folderId, { name })
    else tree.patchPage(p.orgId, (e.payload as CreatePageP).pageId, { name })
    queue.resend(e.commandId, { ...e.payload, name }, { ...e.meta, renames: n + 1 })
    return true
  }
}

/** The state of a row whose create the server has not confirmed, or refused. */
function unconfirmed(e: OutboxEntry) {
  return {
    pending: e.state !== 'failed',
    failed: e.state === 'failed' ? kbErrorCopy(e.error ?? { code: 'unavailable' }) : undefined,
    commandId: e.commandId,
  }
}
