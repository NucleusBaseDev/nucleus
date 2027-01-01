import { NodeViewContent, NodeViewWrapper, useEditorState, type ReactNodeViewProps } from '@tiptap/react'
import { useEffect } from 'react'
import { ChevronIcon } from '../icons'
import { setTogglesOpen } from '../schema/toggle'
import { classes } from '../../ui/classes'
import block from '../block.module.css'
import styles from './ToggleView.module.css'

/**
 * Toggle block: the chevron (aria-expanded; click, Enter or Space) shows
 * or hides the blocks after the summary. Open state is view-only.
 */
export function ToggleView({ node, editor, getPos }: ReactNodeViewProps) {
  const id = node.attrs.id as string | null
  const summary = node.firstChild?.textContent ?? ''

  const setOpen = (v: boolean) => {
    if (id) setTogglesOpen(editor, [id], v)
  }

  // Read again after every transaction: what opens it from elsewhere sends one (setTogglesOpen), and the caret in the hidden body opens the toggle, so it is never invisible.
  const { open, caretInBody } = useEditorState({
    editor,
    selector: ({ editor: e }) => {
      const open = !!id && e.storage.toggle.open.has(id)
      const closed = { open, caretInBody: false }
      const pos = getPos()
      if (typeof pos !== 'number') return closed
      const t = e.state.doc.nodeAt(pos)
      if (t?.type.name !== 'toggle' || !t.firstChild) return closed
      const { from, to } = e.state.selection
      return { open, caretInBody: from >= pos + 1 + t.firstChild.nodeSize && to <= pos + t.nodeSize }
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
