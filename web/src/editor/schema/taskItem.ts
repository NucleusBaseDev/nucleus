import { TaskItem as BaseTaskItem } from '@tiptap/extension-list'
import type { Node as PMNode } from '@tiptap/pm/model'

const label = (node: PMNode) => `${node.attrs.checked ? 'Done' : 'To do'}: ${node.textContent || 'empty item'}`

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
      }
      sync(node)
      // Keep the text selection where it is when pointing at the box.
      box.addEventListener('mousedown', (e) => e.preventDefault())
      box.addEventListener('change', () => {
        const pos = getPos()
        if (!editor.isEditable || typeof pos !== 'number') {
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
