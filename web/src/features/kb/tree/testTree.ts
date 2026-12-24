import type { FolderRow, PageMetaRow } from '../../../data/kb'
import { buildTree } from '../../../data/kbHooks'

const now = '2026-11-27T10:00:00Z'

/**
 * A small tree for the hooks' tests:
 *
 *     Alpha (f1)
 *       Inner (f2)
 *         Leaf (p1)
 *     Beta (f3)
 *     Bean (p2)
 */
export function testTree() {
  const folder = (id: string, parentId: string | null, name: string): FolderRow => ({ id, workspaceId: 'ws', parentId, name, isHome: !parentId, revision: 1, updatedAt: now })
  const page = (id: string, folderId: string, name: string): PageMetaRow => ({ id, workspaceId: 'ws', folderId, name, revision: 1, contentRevision: 1, updatedAt: now })
  const folders = [folder('home', null, 'Home'), folder('f1', 'home', 'Alpha'), folder('f2', 'f1', 'Inner'), folder('f3', 'home', 'Beta')]
  const pages = [page('p1', 'f2', 'Leaf'), page('p2', 'home', 'Bean')]
  return buildTree(
    { workspaceId: 'ws', homeFolderId: 'home', folderIds: folders.map((f) => f.id), pageIds: pages.map((p) => p.id) },
    (id) => folders.find((f) => f.id === id),
    (id) => pages.find((p) => p.id === id),
  )
}
