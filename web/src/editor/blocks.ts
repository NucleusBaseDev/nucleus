import { Fragment, type Node as PMNode } from '@tiptap/pm/model'
import { NodeSelection, TextSelection, type EditorState, type Transaction } from '@tiptap/pm/state'
import { cellStart } from './schema/table'

type Dispatch = ((tr: Transaction) => void) | undefined

/**
 * The block Alt+↑/↓ moves for the current selection: a selected block
 * itself; for text, its textblock, except the first paragraph of a list
 * item moves the item, a toggle summary moves the toggle and a table cell
 * moves the table.
 */
export function movableBlockPos(state: EditorState): number | null {
  const sel = state.selection
  if (sel instanceof NodeSelection) return sel.node.isBlock ? sel.from : null
  const { $from } = sel
  let d = $from.depth
  if (d === 0) return null
  const name = $from.node(d).type.name
  if (name === 'toggleSummary') d -= 1
  else if (name === 'tableHeader' || name === 'tableCell') d -= 2
  else if (d > 1 && $from.index(d - 1) === 0 && ['listItem', 'taskItem'].includes($from.node(d - 1).type.name)) d -= 1
  if (d < 1) return null
  return $from.before(d)
}

/** Swap the block at pos with its previous (-1) or next (+1) sibling; the selection moves with it. */
export function moveBlock(state: EditorState, dispatch: Dispatch, pos: number, dir: -1 | 1): boolean {
  const $pos = state.doc.resolve(pos)
  const parent = $pos.parent
  const index = $pos.index()
  const target = index + dir
  if (target < 0 || target >= parent.childCount) return false
  const node = parent.child(index)
  const other = parent.child(target)
  const lo = Math.min(index, target)
  const pair = dir < 0 ? [node, other] : [other, node]
  if (!parent.canReplace(lo, lo + 2, Fragment.from(pair))) return false
  if (!dispatch) return true

  const from = dir < 0 ? pos - other.nodeSize : pos
  const to = from + node.nodeSize + other.nodeSize
  const newPos = dir < 0 ? from : from + other.nodeSize
  const sel = state.selection
  const tr = state.tr.replaceWith(from, to, Fragment.from(pair))
  if (sel instanceof NodeSelection && sel.from === pos) {
    tr.setSelection(NodeSelection.create(tr.doc, newPos))
  } else {
    const shift = newPos - pos
    const inside = (p: number) => p >= pos && p <= pos + node.nodeSize
    if (inside(sel.anchor) && inside(sel.head)) tr.setSelection(TextSelection.create(tr.doc, sel.anchor + shift, sel.head + shift))
  }
  dispatch(tr.scrollIntoView())
  return true
}

/** Delete the block at pos; the caret goes to the nearest text after (or before) it. */
export function deleteBlock(state: EditorState, dispatch: Dispatch, pos: number): boolean {
  const node = state.doc.nodeAt(pos)
  if (!node) return false
  const $pos = state.doc.resolve(pos)
  const tr = state.tr
  if ($pos.parent.childCount === 1 && $pos.depth === 0) {
    tr.replaceWith(pos, pos + node.nodeSize, state.schema.nodes.paragraph.create())
  } else {
    tr.delete(pos, pos + node.nodeSize)
  }
  const at = Math.min(tr.mapping.map(pos), tr.doc.content.size)
  tr.setSelection(TextSelection.near(tr.doc.resolve(at)))
  dispatch?.(tr.scrollIntoView())
  return true
}

// ---------- Table operations: rows and columns (the header row stays first) ----------

export type TableOp =
  | { kind: 'insertRow'; row: number; where: 'above' | 'below' }
  | { kind: 'deleteRow'; row: number }
  | { kind: 'moveRow'; row: number; dir: -1 | 1 }
  | { kind: 'insertColumn'; col: number; where: 'left' | 'right' }
  | { kind: 'deleteColumn'; col: number }
  | { kind: 'moveColumn'; col: number; dir: -1 | 1 }

/** Whether op applies to a table of this size (row 0 is the header row). */
export function canTableOp(table: PMNode, op: TableOp): boolean {
  const rows = table.childCount
  const cols = table.child(0).childCount
  // A stale index (after undo, or a menu opened on an older table) never applies.
  if ('row' in op && (op.row < 0 || op.row >= rows)) return false
  if ('col' in op && (op.col < 0 || op.col >= cols)) return false
  switch (op.kind) {
    case 'insertRow':
      return op.where === 'below' || op.row > 0
    case 'deleteRow':
      return op.row > 0
    case 'moveRow':
      return op.row > 0 && op.row + op.dir > 0 && op.row + op.dir < rows
    case 'insertColumn':
      return true
    case 'deleteColumn':
      return cols > 1
    case 'moveColumn':
      return op.col + op.dir >= 0 && op.col + op.dir < cols
  }
}

/** Apply op to the table at tablePos and put the caret in the affected cell. */
export function tableOp(state: EditorState, dispatch: Dispatch, tablePos: number, op: TableOp): boolean {
  const table = state.doc.nodeAt(tablePos)
  if (!table || table.type.name !== 'table' || !canTableOp(table, op)) return false
  if (!dispatch) return true
  const { tableRow, tableHeader, tableCell } = state.schema.nodes
  const grid: PMNode[][] = []
  const rowNodes: (PMNode | null)[] = []
  table.forEach((row) => {
    rowNodes.push(row)
    const cells: PMNode[] = []
    row.forEach((c) => cells.push(c))
    grid.push(cells)
  })
  const cols = grid[0].length
  let focusRow = 0
  let focusCol = 0
  const swap = <T>(a: T[], i: number, j: number) => ([a[i], a[j]] = [a[j], a[i]])

  switch (op.kind) {
    case 'insertRow': {
      const at = op.where === 'above' ? op.row : op.row + 1
      grid.splice(at, 0, Array.from({ length: cols }, () => tableCell.create()))
      rowNodes.splice(at, 0, null)
      focusRow = at
      break
    }
    case 'deleteRow':
      grid.splice(op.row, 1)
      rowNodes.splice(op.row, 1)
      focusRow = Math.min(op.row, grid.length - 1)
      break
    case 'moveRow':
      swap(grid, op.row, op.row + op.dir)
      swap(rowNodes, op.row, op.row + op.dir)
      focusRow = op.row + op.dir
      break
    case 'insertColumn': {
      const at = op.where === 'left' ? op.col : op.col + 1
      grid.forEach((cells, r) => cells.splice(at, 0, (r === 0 ? tableHeader : tableCell).create()))
      focusCol = at
      break
    }
    case 'deleteColumn':
      grid.forEach((cells) => cells.splice(op.col, 1))
      focusCol = Math.min(op.col, cols - 2)
      break
    case 'moveColumn':
      grid.forEach((cells) => swap(cells, op.col, op.col + op.dir))
      focusCol = op.col + op.dir
      break
  }

  const rows = grid.map((cells, r) => tableRow.create(rowNodes[r] ? { ...rowNodes[r]!.attrs } : null, cells))
  const next = table.type.create({ ...table.attrs }, rows)
  const tr = state.tr.replaceWith(tablePos, tablePos + table.nodeSize, next)
  const start = cellStart(next, tablePos, focusRow, focusCol)
  tr.setSelection(TextSelection.create(tr.doc, start))
  dispatch(tr.scrollIntoView())
  return true
}

/** A new table: a header row and two body rows of three columns. Returns the node. */
export function newTable(state: EditorState, cols = 3, bodyRows = 2): PMNode {
  const { table, tableRow, tableHeader, tableCell } = state.schema.nodes
  const row = (type: typeof tableCell) => tableRow.create(null, Array.from({ length: cols }, () => type.create()))
  return table.create(null, [row(tableHeader), ...Array.from({ length: bodyRows }, () => row(tableCell))])
}
