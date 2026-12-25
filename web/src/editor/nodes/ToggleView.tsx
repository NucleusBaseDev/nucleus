import { NodeViewContent, NodeViewWrapper, useEditorState, type ReactNodeViewProps } from '@tiptap/react'
import { useEffect, useReducer } from 'react'
import { ChevronIcon } from '../icons'
import { classes } from '../../ui/classes'
import block from '../block.module.css'
import styles from './ToggleView.module.css'

/**
 * Toggle block: the chevron (aria-expanded; click, Enter or Space) shows
 * or hides the blocks after the summary. Open state is view-only.
 */
export function ToggleView({ node, editor, getPos }: ReactNodeViewProps) {
  const [, rerender] = useReducer((x: number) => x + 1, 0)
  const id = node.attrs.id as string | null
  const openSet = editor.storage.toggle.open
  const open = !!id && openSet.has(id)
  const summary = node.firstChild?.textContent ?? ''

  const setOpen = (v: boolean) => {
    if (!id) return
    if (v) openSet.add(id)
    else openSet.delete(id)
    rerender()
  }

  // Re-checked on every selection change: the caret in the hidden body opens the toggle, so it is never invisible.
  const caretInBody = useEditorState({
    editor,
    selector: ({ editor: e }) => {
      const pos = getPos()
      if (typeof pos !== 'number') return false
      const t = e.state.doc.nodeAt(pos)
      if (t?.type.name !== 'toggle' || !t.firstChild) return false
      const { from, to } = e.state.selection
      return from >= pos + 1 + t.firstChild.nodeSize && to <= pos + t.nodeSize
    },
  })
  useEffect(() => {
    if (caretInBody && !open) setOpen(true)
  })

  return (
    <NodeViewWrapper className={classes(block.block, styles.toggleBlock)} data-open={open || undefined}>
      <button
        type="button"
        className={styles.toggleChevron}
        contentEditable={false}
        aria-expanded={open}
        aria-label={`Toggle ${summary || 'block'}`}
        onMouseDown={(e) => e.preventDefault()}
        onClick={() => setOpen(!open)}
      >
        <ChevronIcon />
      </button>
      <NodeViewContent className={styles.toggleContent} />
    </NodeViewWrapper>
  )
}
