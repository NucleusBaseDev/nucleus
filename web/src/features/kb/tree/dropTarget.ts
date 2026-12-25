import type { TreeModel, TreeNode } from '../../../data/kbHooks'
import type { Row } from './visibleRows'

/** The folder a drop goes into, and where in the tree its line is drawn. */
export type Drop = { folderId: string; top: number; left: number }

// TreeRow.module.css: a root row's chevron sits on the Knowledge header's chevron
// (TREE_BASE from the tree's edge), and each level indents one step.
const INDENT = 16
const TREE_BASE = 10
/** Where a row of this depth starts. */
const indentOf = (depth: number) => TREE_BASE + depth * INDENT

/** Where `dragged` would land at this point of the window; null where it can't. */
export function dropTarget({ x, y, dragged, tree, rows, model }: { x: number; y: number; dragged: TreeNode; tree: HTMLElement | null; rows: Row[]; model: TreeModel }): Drop | null {
  const box = tree?.getBoundingClientRect()
  if (!tree || !box || x < box.left || x > box.right || y < box.top - 8 || y > box.bottom + 24) return null
  const el = document.elementFromPoint(x, y)?.closest<HTMLElement>('[data-tree-row]')
  if (!el) {
    // Below the last row: Home.
    return y > box.top ? { folderId: model.homeId, top: tree.scrollHeight, left: indentOf(0) + 4 } : null
  }
  const row = rows.find((r) => r.id === el.dataset.id)
  if (!row) return null
  const rect = el.getBoundingClientRect()
  const folderId = row.kind === 'folder' ? row.id : row.parentId
  // A folder never drops into itself or a folder inside it: no line, no move.
  if (dragged.kind === 'folder' && inside(model, folderId, dragged.id)) return null
  const depth = row.kind === 'folder' ? row.depth + 1 : row.depth
  return { folderId, top: rect.bottom - box.top + tree.scrollTop, left: indentOf(depth) + 4 }
}

/** Whether a folder is `ancestor` or somewhere inside it. */
function inside(model: TreeModel, folderId: string, ancestor: string) {
  const seen = new Set<string>()
  for (let cur: string | null | undefined = folderId; cur && !seen.has(cur); cur = model.folders.get(cur)?.parentId) {
    if (cur === ancestor) return true
    seen.add(cur)
  }
  return false
}
