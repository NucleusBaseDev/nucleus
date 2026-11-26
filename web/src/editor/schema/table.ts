import { Node, mergeAttributes } from '@tiptap/core'
import { Fragment, Slice, type Node as PMNode, type Schema } from '@tiptap/pm/model'
import { Plugin, PluginKey, TextSelection, type EditorState, type Transaction } from '@tiptap/pm/state'

// table > tableRow > tableHeader | tableCell. Cells hold inline content
// (`<br>` for line breaks in Markdown); the first row is header cells and
// every row has the same width (doc.tableShape). No prosemirror-tables:
// its colspan/rowspan/colwidth attrs are not in the doc.

export function tableShapeOK(table: PMNode): boolean {
  if (table.childCount === 0) return false
  const width = table.child(0).childCount
  if (width === 0) return false
  let ok = true
  table.forEach((row, _o, i) => {
    if (row.childCount !== width) ok = false
    const want = i === 0 ? 'tableHeader' : 'tableCell'
    row.forEach((cell) => {
      if (cell.type.name !== want) ok = false
    })
  })
  return ok
}

/** A table rebuilt to the doc shape: header first row, body rows after, rows padded to one width. */
export function fixTable(schema: Schema, table: PMNode): PMNode {
  if (tableShapeOK(table)) return table
  let width = 1
  table.forEach((row) => (width = Math.max(width, row.childCount)))
  const rows: PMNode[] = []
  table.forEach((row, _o, i) => {
    const type = i === 0 ? schema.nodes.tableHeader : schema.nodes.tableCell
    const cells: PMNode[] = []
    row.forEach((cell) => cells.push(type.create({ ...cell.attrs }, cell.content)))
    while (cells.length < width) cells.push(type.create())
    rows.push(schema.nodes.tableRow.create({ ...row.attrs }, cells))
  })
  return table.type.create({ ...table.attrs }, rows)
}

function fixPasted(schema: Schema, fragment: Fragment): Fragment {
  const nodes: PMNode[] = []
  fragment.forEach((node) => {
    if (node.type.name === 'table') nodes.push(fixTable(schema, node))
    else if (!node.isLeaf && node.isBlock) nodes.push(node.copy(fixPasted(schema, node.content)))
    else nodes.push(node)
  })
  return Fragment.from(nodes)
}

/** Positions [from, to] in the final doc touched by the transaction's steps. */
export function changedRanges(tr: Transaction): [number, number][] {
  const out: [number, number][] = []
  tr.mapping.maps.forEach((map, i) => {
    map.forEach((_os, _oe, ns, ne) => {
      const rest = tr.mapping.slice(i + 1)
      out.push([rest.map(ns, -1), rest.map(ne, 1)])
    })
  })
  return out
}

function tablesValid(tr: Transaction): boolean {
  let ok = true
  const size = tr.doc.content.size
  for (const [from, to] of changedRanges(tr)) {
    tr.doc.nodesBetween(Math.max(0, Math.min(from, size)), Math.max(0, Math.min(to, size)), (node) => {
      if (!ok) return false
      if (node.type.name === 'table') {
        if (!tableShapeOK(node)) ok = false
        return false
      }
      return !node.isTextblock
    })
    if (!ok) break
  }
  return ok
}

/** The cell holding the selection: its depth, table position, row and column. */
export function cellContext(state: EditorState) {
  const { $from } = state.selection
  for (let d = $from.depth; d > 2; d--) {
    const n = $from.node(d)
    if (n.type.name === 'tableHeader' || n.type.name === 'tableCell') {
      return {
        cellDepth: d,
        tablePos: $from.before(d - 2),
        table: $from.node(d - 2),
        row: $from.index(d - 2),
        col: $from.index(d - 1),
      }
    }
  }
  return null
}

/** Position just inside the cell at (row, col) of the table at tablePos. */
export function cellStart(table: PMNode, tablePos: number, row: number, col: number): number {
  let pos = tablePos + 1
  for (let r = 0; r < row; r++) pos += table.child(r).nodeSize
  pos += 1
  const tr = table.child(row)
  for (let c = 0; c < col; c++) pos += tr.child(c).nodeSize
  return pos + 1
}

function goToCell(state: EditorState, dispatch: ((tr: Transaction) => void) | undefined, dir: 1 | -1): boolean {
  const ctx = cellContext(state)
  if (!ctx) return false
  const width = ctx.table.child(0).childCount
  let row = ctx.row
  let col = ctx.col + dir
  if (col >= width) {
    col = 0
    row++
  } else if (col < 0) {
    col = width - 1
    row--
  }
  if (row < 0) return true
  const tr = state.tr
  let table = ctx.table
  if (row >= table.childCount) {
    // Tab in the last cell adds a row.
    const cells = Array.from({ length: width }, () => state.schema.nodes.tableCell.create())
    tr.insert(ctx.tablePos + table.nodeSize - 1, state.schema.nodes.tableRow.create(null, cells))
    table = tr.doc.nodeAt(ctx.tablePos)!
  }
  const start = cellStart(table, ctx.tablePos, row, col)
  const end = start + table.child(row).child(col).content.size
  tr.setSelection(TextSelection.create(tr.doc, start, end)).scrollIntoView()
  dispatch?.(tr)
  return true
}

export const Table = Node.create({
  name: 'table',
  // Above the core Enter/Backspace handlers, which would split or join cells.
  priority: 200,
  group: 'block',
  content: 'tableRow+',
  isolating: true,
  draggable: true,

  parseHTML() {
    return [{ tag: 'table' }]
  },

  renderHTML({ HTMLAttributes }) {
    return ['table', mergeAttributes(HTMLAttributes), ['tbody', 0]]
  },

  addKeyboardShortcuts() {
    const inCell = () => cellContext(this.editor.state) !== null
    const hardBreak = () => {
      if (!inCell()) return false
      const { state, view } = this.editor
      view.dispatch(state.tr.replaceSelectionWith(state.schema.nodes.hardBreak.create(), false).scrollIntoView())
      return true
    }
    return {
      Enter: hardBreak,
      'Shift-Enter': hardBreak,
      'Mod-Enter': hardBreak,
      Tab: () => goToCell(this.editor.state, this.editor.view.dispatch, 1),
      'Shift-Tab': () => goToCell(this.editor.state, this.editor.view.dispatch, -1),
      // Never join a cell into its neighbour.
      Backspace: () => {
        const { selection } = this.editor.state
        return inCell() && selection.empty && selection.$from.parentOffset === 0
      },
      Delete: () => {
        const { selection } = this.editor.state
        return inCell() && selection.empty && selection.$from.parentOffset === selection.$from.parent.content.size
      },
    }
  },

  addProseMirrorPlugins() {
    const schema = this.editor.schema
    return [
      new Plugin({
        key: new PluginKey('tableShape'),
        // An edit that would leave a table outside the doc shape is refused.
        filterTransaction: (tr) => !tr.docChanged || tablesValid(tr),
        props: {
          transformPasted: (slice) => new Slice(fixPasted(schema, slice.content), slice.openStart, slice.openEnd),
        },
      }),
    ]
  },
})

export const TableRow = Node.create({
  name: 'tableRow',
  content: '(tableHeader | tableCell)+',

  parseHTML() {
    return [{ tag: 'tr' }]
  },

  renderHTML({ HTMLAttributes }) {
    return ['tr', mergeAttributes(HTMLAttributes), 0]
  },
})

export const TableHeader = Node.create({
  name: 'tableHeader',
  content: 'inline*',
  isolating: true,

  parseHTML() {
    return [{ tag: 'th' }]
  },

  renderHTML({ HTMLAttributes }) {
    return ['th', mergeAttributes(HTMLAttributes), 0]
  },
})

export const TableCell = Node.create({
  name: 'tableCell',
  content: 'inline*',
  isolating: true,

  parseHTML() {
    return [{ tag: 'td' }]
  },

  renderHTML({ HTMLAttributes }) {
    return ['td', mergeAttributes(HTMLAttributes), 0]
  },
})
