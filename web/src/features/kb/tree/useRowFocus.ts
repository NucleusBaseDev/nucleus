import { useRef } from 'react'
import { updateTreeUi, type TreeUi } from '../treeUi'
import type { Row } from './visibleRows'

/** The tree's roving focus: the one row Tab reaches (the last focused, else the open page, else the first), and moving focus to a row. */
export function useRowFocus({ orgId, ui, rows, activePageId }: { orgId: string; ui: TreeUi; rows: Row[]; activePageId?: string }) {
  const tree = useRef<HTMLDivElement>(null)
  const focusId = ui.focus && rows.some((r) => r.id === ui.focus) ? ui.focus : (rows.find((r) => r.id === activePageId)?.id ?? rows[0]?.id)
  const focusRow = (id: string | undefined) => {
    if (!id) return
    updateTreeUi(orgId, () => ({ focus: id }))
    // The row may only be drawn, or its menu or dialog gone, by the next frame.
    requestAnimationFrame(() => tree.current?.querySelector<HTMLElement>(`[data-tree-row][data-id="${CSS.escape(id)}"]`)?.focus())
  }
  return { tree, focusId, focusRow }
}
