// The commands that change one field of a folder or page: the row changes at
// once, and a refusal puts back what the change replaced. Each command says
// only which fields it reads and writes; the rest is the same for all.

import type { QueryClient } from '@tanstack/react-query'
import type { FolderJSON, PageMetaJSON } from './client'
import { kbErrorCopy } from './kbErrors'
import { kbKeys, type FolderRow, type KbEvent, type PageMetaRow } from './kbRows'
import type { KbTree } from './kbTree'
import type { CommandHandler, CommandQueue } from './queue'
import type { Signals } from './signals'

export type ItemKind = 'folder' | 'page'
export type RenameFolderP = { orgId: string; folderId: string; name: string }
export type MoveFolderP = { orgId: string; folderId: string; parentId: string }
export type RenamePageP = { orgId: string; pageId: string; name: string }
export type MovePageP = { orgId: string; pageId: string; folderId: string }
export type PurposeP = { orgId: string; folderId: string; purpose: string }
export type TemplateP = { orgId: string; pageId: string; isTemplate: boolean }
export type TagP = { orgId: string; itemKind: ItemKind; itemId: string }

type Deps = { qc: QueryClient; queue: CommandQueue; tree: KbTree; signals: Signals<KbEvent> }

/** What one command changes: `read` is what a refusal puts back, `write` the change. */
type Field<P> = {
  id: (p: P) => string
  kind: ItemKind | ((p: P) => ItemKind)
  read: (row: FolderRow & PageMetaRow) => Record<string, unknown>
  write: (p: P) => Record<string, unknown>
  allowed?: (p: P) => boolean
  /** It can change which AI tag a page has: the open page's note is read again. */
  tags?: boolean
  /** The item's name in an announcement when its row is gone. */
  label: (p: P) => string
}

export function registerKbFields(deps: Deps) {
  const { queue, tree } = deps
  const register = <P extends { orgId: string }>(name: string, f: Field<P>) => queue.register(name, fieldHandler(deps, f))

  register<RenameFolderP>('kb.RenameFolder', {
    kind: 'folder',
    id: (p) => p.folderId,
    read: (r) => ({ name: r.name }),
    write: (p) => ({ name: p.name }),
    label: (p) => p.name,
  })
  register<MoveFolderP>('kb.MoveFolder', {
    kind: 'folder',
    id: (p) => p.folderId,
    read: (r) => ({ parentId: r.parentId }),
    write: (p) => ({ parentId: p.parentId }),
    tags: true,
    // A move into itself or below would make a cycle: shown unchanged until the server answers.
    allowed: (p) => !tree.within(p.orgId, p.parentId, p.folderId),
    label: () => 'folder',
  })
  register<RenamePageP>('kb.RenamePage', {
    kind: 'page',
    id: (p) => p.pageId,
    read: (r) => ({ name: r.name }),
    write: (p) => ({ name: p.name }),
    label: (p) => p.name,
  })
  register<MovePageP>('kb.MovePage', {
    kind: 'page',
    id: (p) => p.pageId,
    read: (r) => ({ folderId: r.folderId }),
    write: (p) => ({ folderId: p.folderId }),
    tags: true,
    label: () => 'page',
  })
  register<PurposeP>('kb.SetFolderPurpose', {
    kind: 'folder',
    id: (p) => p.folderId,
    read: (r) => ({ purpose: r.purpose ?? '' }),
    write: (p) => ({ purpose: p.purpose }),
    label: () => 'folder',
  })
  register<TemplateP>('kb.SetPageTemplate', {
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
    register<TagP>(name, {
      kind: (p) => p.itemKind,
      id: (p) => p.itemId,
      read: (r) => ({ tag: r.tag ?? '' }),
      write: () => ({ tag }),
      tags: true,
      label: (p) => p.itemKind,
    })
  }
}

function fieldHandler<P extends { orgId: string }>({ qc, queue, tree, signals }: Deps, f: Field<P>): CommandHandler {
  const kindOf = (p: P) => (typeof f.kind === 'function' ? f.kind(p) : f.kind)
  const get = (p: P, id: string) => (kindOf(p) === 'folder' ? tree.folder(p.orgId, id) : tree.pageMeta(p.orgId, id)) as (FolderRow & PageMetaRow) | undefined
  const patch = (p: P, id: string, v: Record<string, unknown>) =>
    kindOf(p) === 'folder' ? tree.patchFolder(p.orgId, id, v) : tree.patchPage(p.orgId, id, v)
  return {
    apply: (e) => {
      const p = e.payload as P
      const row = get(p, f.id(p))
      if (!row || (f.allowed && !f.allowed(p))) return undefined
      const prev = f.read(row)
      patch(p, f.id(p), f.write(p))
      return prev
    },
    acked: (e, res) => {
      const row = res as FolderJSON & PageMetaJSON
      const p = e.payload as P
      const cur = get(p, row.id)
      if (kindOf(p) === 'folder') tree.setFolder(e.orgId, { ...cur, ...(row as FolderJSON), pending: false, failed: undefined })
      else tree.setPageMeta(e.orgId, { ...cur, ...(row as PageMetaJSON), pending: false, failed: undefined })
      tree.changedRow(row.workspaceId, kindOf(p), row.id, row.revision)
      tree.reapplyFor(row.id)
      // This tab's own live events are skipped (live.ts).
      if (f.tags) void qc.invalidateQueries({ queryKey: kindOf(p) === 'folder' ? [...kbKeys.all(e.orgId), 'pageContent'] : kbKeys.pageContent(e.orgId, row.id) })
    },
    rejected: (e, err) => {
      const p = e.payload as P
      const id = f.id(p)
      if (e.prev && typeof e.prev === 'object') {
        patch(p, id, e.prev as Record<string, unknown>)
        // Later changes of the same field replaced this one's optimistic value: they now roll back to what it replaced.
        for (const x of queue.entries()) if (x.name === e.name && x.target === e.target) queue.update(x, { prev: e.prev })
      }
      queue.dropFollowing(e)
      tree.reapplyFor(id)
      // Tagged elsewhere since the tree loaded: fetch it, so the tag to remove shows.
      if (err.details?.reason === 'tagged') void qc.invalidateQueries({ queryKey: [...kbKeys.all(p.orgId), 'tree'] })
      // The Undo message says why an undo was refused (features/undo).
      if (e.meta?.undo) return
      signals.emit({ kind: 'rejected', orgId: e.orgId, id, name: get(p, id)?.name ?? f.label(p), message: kbErrorCopy(err), create: !!e.create })
    },
    // A failed change the user discards: put back what it replaced.
    discarded: (e) => {
      const p = e.payload as P
      if (e.prev && typeof e.prev === 'object') patch(p, f.id(p), e.prev as Record<string, unknown>)
      tree.reapplyFor(f.id(p))
    },
  }
}
