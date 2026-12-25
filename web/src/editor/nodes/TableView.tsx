import { NodeViewContent, NodeViewWrapper, useEditorState, type ReactNodeViewProps } from '@tiptap/react'
import { useLayoutEffect, useRef, useState, type MouseEvent } from 'react'
import { ActionMenu, type MenuAction } from '../ActionMenu'
import { BlockHandle } from '../BlockHandle'
import { canTableOp, tableOp, type TableOp } from '../blocks'
import { useEditable } from '../editable'
import { MoreIcon } from '../icons'
import { cellContext } from '../schema/table'
import { useRelayout } from '../useRelayout'
import { classes } from '../../ui/classes'
import block from '../block.module.css'
import styles from './TableView.module.css'

type Cell = { row: number; col: number }

/**
 * Table: block handle, plus a row control and a column control on the
 * hovered cell or the cell holding the caret, with insert, move and delete.
 * The header row stays first.
 */
export function TableView({ node, editor, getPos, selected, selectionInside }: ReactNodeViewProps) {
  const wrap = useRef<HTMLDivElement>(null)
  const editable = useEditable()
  const [hover, setHover] = useState<Cell | null>(null)
  const tableId = node.attrs.id as string | null
  const caretAt = useEditorState({
    editor,
    selector: ({ editor: e }) => {
      const ctx = cellContext(e.state)
      return ctx ? { table: ctx.table.attrs.id as string | null, row: ctx.row, col: ctx.col } : null
    },
  })
  const caret: Cell | null = caretAt && caretAt.table === tableId ? { row: caretAt.row, col: caretAt.col } : null
  // The cell being edited wins; hovering shows controls for a table the caret is not in.
  const cell = caret ?? hover
  const [place, setPlace] = useState<{ rowTop: number; rowH: number; colLeft: number; colW: number } | null>(null)

  const row = cell?.row ?? -1
  const col = cell?.col ?? -1
  // Controls follow the cell when the table scrolls sideways, the page scrolls or the layout changes.
  const relayout = useRelayout(wrap, row >= 0)
  useLayoutEffect(() => {
    const table = wrap.current?.querySelector('table')
    if (row < 0 || !table || !wrap.current) {
      setPlace(null)
      return
    }
    const el = table.rows[row]?.cells[col]
    if (!el) {
      setPlace(null)
      return
    }
    const box = wrap.current.getBoundingClientRect()
    const r = el.getBoundingClientRect()
    setPlace({ rowTop: r.top - box.top, rowH: r.height, colLeft: r.left - box.left, colW: r.width })
  }, [row, col, node, relayout])

  const run = (op: TableOp) => () => {
    const pos = getPos()
    if (typeof pos !== 'number') return
    editor.view.focus()
    tableOp(editor.state, editor.view.dispatch, pos, op)
    setHover(null)
  }
  const action = (label: string, op: TableOp): MenuAction => ({ label, onSelect: run(op), disabled: !canTableOp(node, op) })

  return (
    <NodeViewWrapper
      ref={wrap}
      // nb-table: prose.css lets a block with this class be wider than the text.
      className={classes('nb-table', styles.tableBlock)}
      data-testid="table-block"
      data-handled=""
      data-active={selected || selectionInside || undefined}
      onMouseOver={(e: MouseEvent) => {
        const td = (e.target as HTMLElement).closest('th, td') as HTMLTableCellElement | null
        if (!td || !wrap.current?.contains(td)) return
        const row = (td.parentElement as HTMLTableRowElement).rowIndex
        if (hover?.row !== row || hover?.col !== td.cellIndex) setHover({ row, col: td.cellIndex })
      }}
      // An open row or column menu keeps its cell.
      onMouseLeave={() => !wrap.current?.querySelector('[data-open]') && setHover(null)}
    >
      <BlockHandle editor={editor} getPos={getPos} name="Table" />
      <div className={styles.tableScroll} data-testid="table-scroll">
        <NodeViewContent<'table'> as="table" className={classes(styles.tableGrid, block.ring)} />
      </div>
      {editable && cell && place && (
        <TableControls cell={cell} place={place} action={action} />
      )}
    </NodeViewWrapper>
  )
}

function TableControls({
  cell,
  place,
  action,
}: {
  cell: Cell
  place: { rowTop: number; rowH: number; colLeft: number; colW: number }
  action: (label: string, op: TableOp) => MenuAction
}) {
  const { row, col } = cell
  return (
    <>
      <span className={styles.rowControl} style={{ top: place.rowTop + place.rowH / 2 }} contentEditable={false}>
        <ActionMenu
          label={`Row ${row + 1} actions`}
          // Over the table, so it never leaves the screen.
          align="end"
          triggerProps={{ className: styles.cellButton }}
          actions={() => [
            action('Insert row above', { kind: 'insertRow', row, where: 'above' }),
            action('Insert row below', { kind: 'insertRow', row, where: 'below' }),
            action('Move row up', { kind: 'moveRow', row, dir: -1 }),
            action('Move row down', { kind: 'moveRow', row, dir: 1 }),
            action('Delete row', { kind: 'deleteRow', row }),
          ]}
        >
          <MoreIcon />
        </ActionMenu>
      </span>
      <span className={styles.columnControl} style={{ left: place.colLeft + place.colW / 2 }} contentEditable={false}>
        <ActionMenu
          label={`Column ${col + 1} actions`}
          triggerProps={{ className: styles.cellButton }}
          actions={() => [
            action('Insert column left', { kind: 'insertColumn', col, where: 'left' }),
            action('Insert column right', { kind: 'insertColumn', col, where: 'right' }),
            action('Move column left', { kind: 'moveColumn', col, dir: -1 }),
            action('Move column right', { kind: 'moveColumn', col, dir: 1 }),
            action('Delete column', { kind: 'deleteColumn', col }),
          ]}
        >
          <MoreIcon />
        </ActionMenu>
      </span>
    </>
  )
}
