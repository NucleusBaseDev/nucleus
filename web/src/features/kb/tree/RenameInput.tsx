import { useEffect, useRef, useState } from 'react'
import type { TreeNode } from '../../../data/kbHooks'
import { useCappedField } from '../../../ui/useCappedField'
import styles from './RenameInput.module.css'

/** The inline rename field: Enter or leaving it saves, Esc keeps the old name. It holds no more than a name may. */
export function RenameInput({
  node,
  errorId,
  onLimit,
  onDone,
}: {
  node: TreeNode
  errorId: string | undefined
  /** The length limit's message while it shows, else null. */
  onLimit: (problem: string | null) => void
  onDone: (n: TreeNode, value: string, refocus: boolean) => void
}) {
  const ref = useRef<HTMLInputElement>(null)
  const done = useRef(false)
  const [value, setValue] = useState(node.name)
  const capped = useCappedField('name', value, setValue)
  const finish = (value: string, refocus: boolean) => {
    if (done.current) return
    done.current = true
    onDone(node, value, refocus)
  }
  const latest = useRef({ finish, onLimit })
  useEffect(() => {
    latest.current = { finish, onLimit }
  })
  useEffect(() => {
    latest.current.onLimit(capped.problem)
  }, [capped.problem])
  useEffect(() => {
    const input = ref.current!
    input.focus()
    input.select()
    // Removed without a blur (the tree closing): what was typed is still saved.
    return () => {
      queueMicrotask(() => {
        if (!input.isConnected) latest.current.finish(input.value, false)
      })
    }
  }, [])
  return (
    <input
      ref={ref}
      className={styles.renameField}
      aria-label={`Rename ${node.name}`}
      aria-describedby={errorId}
      {...capped.props}
      onKeyDown={(e) => {
        e.stopPropagation()
        if (e.nativeEvent.isComposing) return
        if (e.key === 'Enter') {
          e.preventDefault()
          finish(e.currentTarget.value, true)
        } else if (e.key === 'Escape') {
          e.preventDefault()
          finish(node.name, true)
        }
      }}
      onBlur={(e) => finish(e.currentTarget.value, false)}
      onClick={(e) => e.stopPropagation()}
    />
  )
}
