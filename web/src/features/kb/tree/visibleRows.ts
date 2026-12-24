import type { FolderRow, PageMetaRow } from '../../../data/kb'
import type { TreeModel, TreeNode } from '../../../data/kbHooks'

/** A folder or page as the tree shows it: with its place among its siblings. */
export type Row = TreeNode & { expanded: boolean; pos: number; size: number }

/** Visible rows, depth-first: folders open in `expanded` show their children. */
export function visibleRows(model: TreeModel, expanded: ReadonlySet<string>): Row[] {
  const out: Row[] = []
  const seen = new Set<string>()
  const walk = (folderId: string) => {
    const kids = model.children(folderId)
    kids.forEach((n, i) => {
      if (seen.has(n.id)) return
      seen.add(n.id)
      const open = n.kind === 'folder' && expanded.has(n.id)
      out.push({ ...n, expanded: open, pos: i + 1, size: kids.length })
      if (open) walk(n.id)
    })
  }
  walk(model.homeId)
  return out
}

/** The stored fields of a folder or page; the other kind's fields are undefined. */
export const storedOf = (node: TreeNode) => node.row as FolderRow & PageMetaRow
