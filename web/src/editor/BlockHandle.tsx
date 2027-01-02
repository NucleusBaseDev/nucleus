import type { Editor } from '@tiptap/core'
import { NodeSelection, TextSelection } from '@tiptap/pm/state'
import { ActionMenu } from './ActionMenu'
import { deleteBlock, moveBlock } from './blocks'
import { useEditable } from './editable'
import { GripIcon } from '../ui/icons'
import styles from './BlockHandle.module.css'

/**
 * The grip on a table, image, code block, attachment or video embed (UX
 * P3; text blocks never get one). It shows on hover and while the caret or
 * focus is inside the block (BlockHandle.module.css), is focusable, drags the block,
 * and opens Move up / Move down / Delete. Read-only text has none.
 */
export function BlockHandle({ editor, getPos, name }: { editor: Editor; getPos: () => number | undefined; name: string }) {
  const editable = useEditable()
  const at = () => {
    const pos = getPos()
    return typeof pos === 'number' ? pos : null
  }
  const can = (dir: -1 | 1) => {
    const pos = at()
    return pos !== null && moveBlock(editor.state, undefined, pos, dir)
  }
  const move = (dir: -1 | 1) => () => {
    const pos = at()
    if (pos === null) return
    const size = editor.state.doc.nodeAt(pos)?.nodeSize ?? 0
    const other = dir < 0 ? editor.state.doc.resolve(pos).nodeBefore : editor.state.doc.resolve(pos + size).nodeAfter
    if (!moveBlock(editor.state, editor.view.dispatch, pos, dir)) return
    // Keep the selection on (or in) the moved block so its handle stays visible.
    const newPos = dir < 0 ? pos - (other?.nodeSize ?? 0) : pos + (other?.nodeSize ?? 0)
    editor.view.focus()
    const node = editor.state.doc.nodeAt(newPos)
    if (node) {
      const sel = node.isAtom ? NodeSelection.create(editor.state.doc, newPos) : TextSelection.near(editor.state.doc.resolve(newPos + 1))
      editor.view.dispatch(editor.state.tr.setSelection(sel))
    }
  }
  if (!editable) return null
  return (
    <ActionMenu
      label={`${name} actions`}
      className={styles.handle}
      testId="block-handle"
      triggerProps={{ className: styles.grip, draggable: true, 'data-drag-handle': '', title: undefined }}
      actions={() => [
        { label: 'Move up', onSelect: move(-1), disabled: !can(-1) },
        { label: 'Move down', onSelect: move(1), disabled: !can(1) },
        {
          label: 'Delete',
          onSelect: () => {
            const pos = at()
            if (pos === null) return
            deleteBlock(editor.state, editor.view.dispatch, pos)
            editor.view.focus()
          },
        },
      ]}
    >
      <GripIcon size={14} />
    </ActionMenu>
  )
}
