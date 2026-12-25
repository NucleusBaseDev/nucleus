import type { CSSProperties, PointerEvent, ReactNode } from 'react'
import type { useNameTip } from './useNameTip'
import { storedOf, type Row } from './visibleRows'
import styles from './TreeRow.module.css'

/**
 * One row of the tree: its place and state for assistive technology and the
 * style sheet, and what the pointer does on it. The row's own content is
 * `children`; a click on a button or field in it opens nothing.
 */
export function TreeRow({ row: r, active, current, tabStop, dragged, describedBy, canEdit, tip, clicksIgnored, onFocus, onPress, onMenu, onOpen, children }: {
  row: Row
  /** The open page. */
  active: boolean
  /** The folder of the open page. */
  current: boolean
  tabStop: boolean
  dragged: boolean
  describedBy: string | undefined
  canEdit: boolean
  tip: ReturnType<typeof useNameTip>
  clicksIgnored: () => boolean
  onFocus: () => void
  onPress: (e: PointerEvent) => void
  onMenu: () => void
  onOpen: () => void
  children: ReactNode
}) {
  const { pending, failed } = storedOf(r)
  return (
    <div
      role="treeitem"
      data-tree-row
      data-id={r.id}
      data-kind={r.kind}
      className={styles.treeRow}
      aria-level={r.depth + 1}
      aria-setsize={r.size}
      aria-posinset={r.pos}
      aria-expanded={r.kind === 'folder' ? r.expanded : undefined}
      aria-current={active ? 'page' : current ? 'location' : undefined}
      aria-selected={active || undefined}
      aria-label={r.name}
      aria-describedby={describedBy}
      aria-busy={pending || undefined}
      tabIndex={tabStop ? 0 : -1}
      data-active={active || undefined}
      data-current={current || undefined}
      data-pending={pending || undefined}
      data-failed={failed ? 'true' : undefined}
      data-drag-source={dragged || undefined}
      style={{ '--depth': r.depth } as CSSProperties}
      onFocus={(e) => {
        if (e.target !== e.currentTarget) return
        onFocus()
        tip.onRowFocus(e.currentTarget)
      }}
      onBlur={tip.onRowBlur}
      onPointerEnter={(e) => {
        if (e.pointerType === 'mouse') tip.onRowEnter(e.currentTarget)
      }}
      onPointerLeave={tip.onRowLeave}
      onPointerDown={onPress}
      // Right-click, the context-menu key and a long-press on touch open the "⋯" menu.
      onContextMenu={(e) => {
        if (!canEdit || (e.target as HTMLElement).closest('input')) return
        e.preventDefault()
        onMenu()
      }}
      onClick={(e) => {
        if (clicksIgnored() || (e.target as HTMLElement).closest('button, input')) return
        onOpen()
      }}
    >
      {children}
    </div>
  )
}
