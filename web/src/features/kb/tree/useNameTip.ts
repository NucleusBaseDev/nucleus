import { useCallback, useEffect, useRef, useState, type RefObject } from 'react'
import { popoverOpen } from '../../../ui/shortcuts'
import { nameCutOff } from '../treeUi'
import type { Row } from './visibleRows'

export type Tip = { id: string; name: string; left: number; top: number }

/** A pause before the full name shows, and before it goes. */
const SHOW_MS = 300
const HIDE_MS = 150

const shownTip = () => document.querySelector<HTMLElement>('[data-tree-tooltip]')

/**
 * The full name of the row with focus or under the pointer, when the row cuts
 * it off. The one that came last wins; the tip stays while the pointer is on
 * it. Escape, scrolling and resizing hide it.
 */
export function useNameTip(tree: RefObject<HTMLElement | null>, rows: Row[]) {
  const [tip, setTip] = useState<Tip | null>(null)
  const triggers = useRef<{ focus: HTMLElement | null; pointer: HTMLElement | null; preferred: 'focus' | 'pointer'; tip: boolean; dismissed: string | null }>({ focus: null, pointer: null, preferred: 'focus', tip: false, dismissed: null })
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined)

  const refresh = useCallback(() => {
    clearTimeout(timer.current)
    const t = triggers.current
    const focused = tree.current?.contains(document.activeElement) ? (document.activeElement as HTMLElement) : null
    const tipId = shownTip()?.dataset.pageId
    if (t.tip && !(t.preferred === 'focus' && nameCutOff(focused) && focused?.dataset.id !== tipId)) return
    if (t.dismissed && t.pointer?.dataset.id !== t.dismissed && focused?.dataset.id !== t.dismissed) t.dismissed = null
    const candidates = t.preferred === 'focus' ? [focused, t.pointer] : [t.pointer, focused]
    // Folders and pages alike: only a name that is cut off.
    const el = candidates.find(nameCutOff)
    if (!el) {
      t.dismissed = null
      timer.current = setTimeout(() => setTip(null), HIDE_MS)
      return
    }
    const id = el.dataset.id!
    if (t.dismissed === id) {
      setTip(null)
      return
    }
    const name = el.getAttribute('aria-label')!
    const rect = el.getBoundingClientRect()
    timer.current = setTimeout(
      () => setTip({ id, name, left: Math.max(8, Math.min(rect.right + 8, window.innerWidth - 248)), top: Math.max(8, Math.min(rect.top, window.innerHeight - 100)) }),
      SHOW_MS,
    )
  }, [tree])

  useEffect(() => {
    const dismiss = (e: KeyboardEvent) => {
      const el = shownTip()
      if (e.key !== 'Escape' || e.isComposing || e.metaKey || e.ctrlKey || e.altKey || !el) return
      // Escape belongs to a rename field, a menu or a list first.
      if ((e.target instanceof HTMLInputElement && e.target.closest('[data-tree-row]')) || popoverOpen(e.target) || document.querySelector('[role="listbox"]')) return
      e.preventDefault()
      e.stopPropagation()
      triggers.current.dismissed = el.dataset.pageId ?? null
      triggers.current.tip = false
      clearTimeout(timer.current)
      setTip(null)
    }
    const hide = () => {
      clearTimeout(timer.current)
      triggers.current.tip = false
      setTip(null)
      refresh()
    }
    window.addEventListener('keydown', dismiss, true)
    window.addEventListener('scroll', hide, true)
    window.addEventListener('resize', hide)
    return () => {
      clearTimeout(timer.current)
      window.removeEventListener('keydown', dismiss, true)
      window.removeEventListener('scroll', hide, true)
      window.removeEventListener('resize', hide)
    }
  }, [refresh])

  // The rows changed under the tip: it follows its row, or goes with it.
  useEffect(() => {
    const t = triggers.current
    if (t.pointer && !t.pointer.isConnected) t.pointer = null
    const tipId = shownTip()?.dataset.pageId
    if (tipId && !rows.some((row) => row.id === tipId)) {
      t.tip = false
      timer.current = setTimeout(() => {
        setTip(null)
        refresh()
      }, 0)
      return
    }
    refresh()
  }, [rows, refresh])

  return {
    tip,
    onRowFocus: (row: HTMLElement) => {
      triggers.current.focus = row
      triggers.current.preferred = 'focus'
      refresh()
    },
    onRowBlur: () => {
      triggers.current.focus = null
      refresh()
    },
    onRowEnter: (row: HTMLElement) => {
      triggers.current.pointer = row
      triggers.current.preferred = 'pointer'
      refresh()
    },
    onRowLeave: () => {
      triggers.current.pointer = null
      refresh()
    },
    onTipEnter: () => {
      triggers.current.tip = true
      clearTimeout(timer.current)
    },
    onTipLeave: () => {
      triggers.current.tip = false
      refresh()
    },
  }
}
