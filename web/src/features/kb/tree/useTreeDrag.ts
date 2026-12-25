import { useEffect, useRef, useState, type PointerEvent as ReactPointerEvent, type RefObject } from 'react'
import type { TreeModel, TreeNode } from '../../../data/kbHooks'
import type { useKbActions } from '../actions'
import { dropTarget, type Drop } from './dropTarget'
import type { Row } from './visibleRows'

/** The pointer moves this far before a press becomes a drag. */
const DRAG_START_PX = 5

/**
 * Drags rows with the mouse into another folder. `press` begins it on a row;
 * `drop` is where the line shows while it lasts. The click that ends a drag
 * is ignored.
 */
export function useTreeDrag({ enabled, tree, rows, model, actions, ignoreClicks }: {
  enabled: boolean
  tree: RefObject<HTMLElement | null>
  rows: Row[]
  model: TreeModel
  actions: ReturnType<typeof useKbActions>
  ignoreClicks: (ms: number) => void
}) {
  const drag = useRef<{ node: TreeNode; x: number; y: number; active: boolean } | null>(null)
  const cancelled = useRef(false)
  const [dragging, setDragging] = useState<string | null>(null)
  const [drop, setDrop] = useState<Drop | null>(null)

  const press = (e: ReactPointerEvent, node: TreeNode) => {
    if (!enabled || e.pointerType !== 'mouse' || e.button !== 0) return
    if ((e.target as HTMLElement).closest('button, input')) return
    cancelled.current = false
    drag.current = { node, x: e.clientX, y: e.clientY, active: false }
  }

  useEffect(() => {
    const targetAt = (e: PointerEvent, dragged: TreeNode) => dropTarget({ x: e.clientX, y: e.clientY, dragged, tree: tree.current, rows, model })
    const move = (e: PointerEvent) => {
      const d = drag.current
      if (!d) return
      if (!d.active) {
        if (Math.hypot(e.clientX - d.x, e.clientY - d.y) < DRAG_START_PX) return
        d.active = true
        setDragging(d.node.id)
      }
      e.preventDefault()
      setDrop(targetAt(e, d.node))
    }
    const cancel = () => {
      drag.current = null
      setDragging(null)
      setDrop(null)
    }
    const key = (e: KeyboardEvent) => {
      if (e.key !== 'Escape' || !drag.current?.active) return
      e.preventDefault()
      e.stopPropagation()
      // The mouse is still down. Its eventual release can synthesize a click.
      cancelled.current = true
      cancel()
    }
    const up = (e: PointerEvent) => {
      const d = drag.current
      if (d?.active || cancelled.current) ignoreClicks(0)
      cancelled.current = false
      cancel()
      if (!d?.active) return
      const t = targetAt(e, d.node)
      if (!t || t.folderId === d.node.id || t.folderId === d.node.parentId) return
      actions.move(d.node.kind, d.node.id, d.node.name, t.folderId)
    }
    window.addEventListener('pointermove', move)
    window.addEventListener('pointerup', up)
    window.addEventListener('pointercancel', cancel)
    window.addEventListener('keydown', key, true)
    return () => {
      window.removeEventListener('pointermove', move)
      window.removeEventListener('pointerup', up)
      window.removeEventListener('pointercancel', cancel)
      window.removeEventListener('keydown', key, true)
    }
  }, [tree, rows, model, actions, ignoreClicks])

  return { dragging, drop, press }
}
