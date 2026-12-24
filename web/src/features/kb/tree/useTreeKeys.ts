import { useRef, type KeyboardEvent } from 'react'
import { toggle } from '../treeUi'
import type { Row } from './visibleRows'

/** Letters typed within this time of each other are one search. */
const TYPE_AHEAD_MS = 700

/**
 * The tree's keys: arrows, Home and End move between rows and open and close
 * folders, Enter opens, F2 renames, Shift+F10 opens the row's menu, and typing
 * goes to the next row whose name starts with it.
 */
export function useTreeKeys({ orgId, homeId, rows, focusId, canEdit, focusRow, open, startRename, openMenu }: {
  orgId: string
  homeId: string
  rows: Row[]
  focusId: string | undefined
  canEdit: boolean
  focusRow: (id: string | undefined) => void
  open: (row: Row) => void
  startRename: (id: string) => void
  openMenu: (id: string) => void
}) {
  const typed = useRef({ text: '', at: 0 })

  const typeAhead = (key: string, i: number) => {
    const t = typed.current
    const now = Date.now()
    t.text = now - t.at > TYPE_AHEAD_MS ? key : t.text + key
    t.at = now
    const q = t.text.toLowerCase()
    const from = t.text.length === 1 ? i + 1 : i
    for (let k = 0; k < rows.length; k++) {
      const cand = rows[(from + k) % rows.length]
      if (cand.name.toLowerCase().startsWith(q)) {
        focusRow(cand.id)
        return
      }
    }
  }

  return (e: KeyboardEvent<HTMLDivElement>) => {
    if ((e.target as HTMLElement).closest('input, button')) return
    const i = rows.findIndex((r) => r.id === focusId)
    const r = rows[i]
    if (!r) return
    const go = (j: number) => {
      e.preventDefault()
      focusRow(rows[Math.max(0, Math.min(rows.length - 1, j))]?.id)
    }
    switch (e.key) {
      case 'ArrowDown':
        return go(i + 1)
      case 'ArrowUp':
        return go(i - 1)
      case 'Home':
        return go(0)
      case 'End':
        return go(rows.length - 1)
      case 'ArrowRight':
        e.preventDefault()
        if (r.kind !== 'folder') return
        if (!r.expanded) toggle(orgId, r.id)
        else if (rows[i + 1]?.parentId === r.id) focusRow(rows[i + 1].id)
        return
      case 'ArrowLeft':
        e.preventDefault()
        if (r.kind === 'folder' && r.expanded) toggle(orgId, r.id)
        else if (r.parentId !== homeId) focusRow(r.parentId)
        return
      case 'Enter':
        e.preventDefault()
        return open(r)
      case 'F2':
        e.preventDefault()
        return startRename(r.id)
      case 'F10':
        if (e.shiftKey && canEdit) {
          e.preventDefault()
          openMenu(r.id)
        }
        return
    }
    // The tree takes every key that could be typed, matched or not: none reaches the
    // screen's single-key shortcuts.
    if (e.key.length === 1 && !e.ctrlKey && !e.metaKey && !e.altKey && e.key !== ' ') {
      e.preventDefault()
      typeAhead(e.key, i)
    }
  }
}
