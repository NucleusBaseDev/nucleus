// The folders and pages of this tab as the query cache holds them: their
// rows, and the ids in each workspace's tree (AD-16), with the read that
// brings both.

import { queryOptions, type QueryClient } from '@tanstack/react-query'
import { getTree } from './client'
import { kbKeys, type FolderRow, type PageMetaRow, type TreeIds } from './kbRows'
import type { CommandQueue } from './queue'

type IdLists = 'folderIds' | 'pageIds'

export class KbTree {
  private readonly qc: QueryClient
  private readonly queue: CommandQueue
  private readonly keptRows = new Set<string>()
  /** Only outstanding reads can predate an acknowledgement. Later reads start fresh. */
  private readonly treeReads = new Set<{ wsId: string; confirmed: Map<string, number> } & Record<IdLists, string[]>>()

  constructor(qc: QueryClient, queue: CommandQueue) {
    this.qc = qc
    this.queue = queue
  }

  // ---- rows -------------------------------------------------------------------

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
   * render, such as opening a project.
   */
  private keepRows(orgId: string) {
    if (this.keptRows.has(orgId)) return
    this.keptRows.add(orgId)
    this.qc.setQueryDefaults([...kbKeys.all(orgId), 'folder'], { gcTime: Infinity })
    this.qc.setQueryDefaults([...kbKeys.all(orgId), 'pageMeta'], { gcTime: Infinity })
  }
  setFolder(orgId: string, row: FolderRow) {
    this.keepRows(orgId)
    this.qc.setQueryData(kbKeys.folder(orgId, row.id), row)
  }
  setPageMeta(orgId: string, row: PageMetaRow) {
    this.keepRows(orgId)
    this.qc.setQueryData(kbKeys.pageMeta(orgId, row.id), row)
  }
  patchFolder(orgId: string, id: string, patch: Partial<FolderRow>) {
    const row = this.folder(orgId, id)
    if (row) this.setFolder(orgId, { ...row, ...patch })
  }
  patchPage(orgId: string, id: string, patch: Partial<PageMetaRow>) {
    const row = this.pageMeta(orgId, id)
    if (row) this.setPageMeta(orgId, { ...row, ...patch })
  }

  /** Whether folder `id` is `ancestor` or inside it, in the cached tree. */
  within(orgId: string, id: string, ancestor: string) {
    const seen = new Set<string>()
    for (let cur: string | null | undefined = id; cur && !seen.has(cur); cur = this.folder(orgId, cur)?.parentId) {
      if (cur === ancestor) return true
      seen.add(cur)
    }
    return false
  }

  // ---- ids --------------------------------------------------------------------

  private patchTree(orgId: string, wsId: string, fn: (t: TreeIds) => TreeIds) {
    const key = kbKeys.tree(orgId, wsId)
    const t = this.qc.getQueryData<TreeIds>(key)
    if (t) this.qc.setQueryData(key, fn(t))
  }
  addId(orgId: string, wsId: string, list: IdLists, id: string) {
    this.patchTree(orgId, wsId, (t) => (t[list].includes(id) ? t : { ...t, [list]: [...t[list], id] }))
  }
  /** A create was acknowledged: a tree read already in flight may have been answered before it. */
  createdId(orgId: string, wsId: string, list: IdLists, id: string) {
    this.addId(orgId, wsId, list, id)
    for (const read of this.treeReads) if (read.wsId === wsId) read[list].push(id)
  }
  changedRow(wsId: string, kind: 'folder' | 'page', id: string, revision: number) {
    for (const read of this.treeReads) if (read.wsId === wsId) read.confirmed.set(`${kind}:${id}`, revision)
  }
  removeId(orgId: string, wsId: string, list: IdLists, id: string) {
    this.patchTree(orgId, wsId, (t) => ({ ...t, [list]: t[list].filter((x) => x !== id) }))
  }

  /** After a row changed under the server's word, put back what later queued commands changed. */
  reapplyFor(target: string) {
    this.queue.reapply((e) => e.target === target)
  }

  // ---- the read ---------------------------------------------------------------

  query(orgId: string, wsId: string) {
    return queryOptions({
      queryKey: kbKeys.tree(orgId, wsId),
      queryFn: async ({ signal }): Promise<TreeIds> => {
        const read = { wsId, confirmed: new Map<string, number>(), folderIds: [] as string[], pageIds: [] as string[] }
        this.treeReads.add(read)
        const t = await getTree(orgId, wsId, signal).finally(() => this.treeReads.delete(read))
        // Once acknowledged, a move or rename is no longer queued for reapplication.
        // The read can still contain an even newer change made in another tab.
        for (const f of t.folders) if (f.revision >= (read.confirmed.get(`folder:${f.id}`) ?? 0)) this.setFolder(orgId, f)
        for (const p of t.pages) if (p.revision >= (read.confirmed.get(`page:${p.id}`) ?? 0)) this.setPageMeta(orgId, p)
        const ids: TreeIds = {
          workspaceId: t.workspaceId,
          homeFolderId: t.homeFolderId,
          // With what this tab created while the read was under way: the answer
          // may predate it, and this tab's own events never read the tree again.
          // Dropping the row would close its rename field.
          folderIds: [...new Set([...t.folders.map((f) => f.id), ...read.folderIds])],
          pageIds: [...new Set([...t.pages.map((p) => p.id), ...read.pageIds])],
        }
        // The server's ids plus what queued commands add (creates not yet confirmed).
        this.qc.setQueryData(kbKeys.tree(orgId, wsId), ids)
        // Not a page in conflict: re-running it would rebuild its stale notice
        // and lose a failed or finished "keep as version".
        this.queue.reapply((e) => e.orgId === orgId && e.name !== 'kb.UpdatePageContent')
        return this.qc.getQueryData<TreeIds>(kbKeys.tree(orgId, wsId)) ?? ids
      },
      staleTime: 30_000,
    })
  }
}
