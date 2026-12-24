import { useState } from 'react'
import type { TreeNode } from '../../../data/kbHooks'

export type TreeDialogState = ReturnType<typeof useTreeDialogs>

/** The folder or page each of the tree's dialogs is open for. */
export function useTreeDialogs() {
  const [moving, setMoving] = useState<TreeNode | null>(null)
  const [describing, setDescribing] = useState<TreeNode | null>(null)
  /** The folder a new page goes into, while its template is chosen. */
  const [picking, setPicking] = useState<TreeNode | null>(null)
  return { moving, setMoving, describing, setDescribing, picking, setPicking }
}
