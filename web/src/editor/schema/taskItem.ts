import type { Editor } from '@tiptap/core'
import { TaskItem as BaseTaskItem } from '@tiptap/extension-list'
import type { Node as PMNode } from '@tiptap/pm/model'

const label = (node: PMNode) => `${node.attrs.checked ? 'Done' : 'To do'}: ${node.textContent || 'empty item'}`

// Check boxes tick apart from editability: a read-only item still takes
// ticks, and a paused save locks them even while the text is edited.
const ticking = new WeakMap<Editor, boolean>()

/** Whether the editor's check boxes can be ticked (unless set, when it is editable). */
export const canTick = (editor: Editor) => ticking.get(editor) ?? !!editor.options.editable

const markLocked = (box: Element, locked: boolean) => {
  if (locked) box.setAttribute('aria-disabled', 'true')
  else box.removeAttribute('aria-disabled')
}

/** Allows or locks the editor's check boxes, those already shown included. */
export function setTicks(editor: Editor, on: boolean) {
  ticking.set(editor, on)
  for (const box of editor.view.dom.querySelectorAll('li[data-type="taskItem"] > label > input')) markLocked(box, !on)
}

/**
 * taskItem{checked} with a plain check box. Unlike TipTap's view, toggling
 * never moves focus (TipTap refocuses the text a frame later, which races
 * with the next key); click toggles here, Space is handled in keys.ts.
 */
export const TaskItem = BaseTaskItem.extend({
  addNodeView() {
    return ({ node, getPos, editor }) => {
      let current = node
      const li = document.createElement('li')
      const wrap = document.createElement('label')
      const box = document.createElement('input')
      const content = document.createElement('div')
      wrap.contentEditable = 'false'
      box.type = 'checkbox'
      li.dataset.type = 'taskItem'
      const sync = (n: PMNode) => {
        li.dataset.checked = String(!!n.attrs.checked)
        box.checked = !!n.attrs.checked
        box.setAttribute('aria-label', label(n))
        markLocked(box, !canTick(editor))
      }
      sync(node)
      // Keep the text selection where it is when pointing at the box.
      box.addEventListener('mousedown', (e) => e.preventDefault())
      box.addEventListener('change', () => {
        const pos = getPos()
        if (!canTick(editor) || typeof pos !== 'number') {
          box.checked = !!current.attrs.checked
          return
        }
        editor.view.dispatch(editor.state.tr.setNodeMarkup(pos, undefined, { ...current.attrs, checked: box.checked }))
      })
      wrap.append(box)
      li.append(wrap, content)
      return {
        dom: li,
        contentDOM: content,
        // The box, and the item's attributes, are this view's own: changing them never redraws the item.
        ignoreMutation: (m) => m.type !== 'selection' && (wrap.contains(m.target) || (m.type === 'attributes' && m.target === li)),
        update: (n) => {
          if (n.type !== current.type) return false
          current = n
          sync(n)
          return true
        },
      }
    }
  },
})
