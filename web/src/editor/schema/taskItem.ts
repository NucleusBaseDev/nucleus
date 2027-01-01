import type { Editor } from '@tiptap/core'
import { TaskItem as BaseTaskItem } from '@tiptap/extension-list'
import type { Node as PMNode } from '@tiptap/pm/model'
import { Plugin, PluginKey } from '@tiptap/pm/state'
import { announce } from '../../ui/announce'
import { choiceOf, countWords, tickItem } from './taskList'

/** An item's name: whether it is done, or chosen in a choice list. */
function label(item: PMNode, choice: boolean): string {
  const [on, off] = choice ? ['Chosen', 'Not chosen'] : ['Done', 'To do']
  return `${item.attrs.checked ? on : off}: ${item.textContent || 'empty item'}`
}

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

/** Ticks or unticks the item at `pos` for the reader, and says a choice list's new count. */
export function tick(editor: Editor, pos: number, checked: boolean) {
  const listAt = () => editor.state.doc.resolve(pos).parent
  const before = listAt()
  const tr = tickItem(editor.state, pos, checked)
  if (!tr) return
  editor.view.dispatch(tr)
  const words = choiceOf(before) && countWords(listAt())
  if (words && words !== countWords(before)) announce(words)
}

/** The boxes of a list's own items, in order. */
export const boxesOf = (list: Element) => [...list.querySelectorAll<HTMLInputElement>(':scope > li > label > input')]

/** One Tab stop for a choose-one list: its choice, or the first item while there is none. */
function syncTabStop(list: Element) {
  const marks = boxesOf(list)
  const stop = marks.find((b) => b.checked) ?? marks[0]
  for (const b of marks) b.tabIndex = b === stop ? 0 : -1
}

// Tells an item's view the kind of its list, '' for things to do. The view
// can't look it up: it is made before it is in its list, and a list whose kind
// changes keeps the views of its items.
const setKind = new WeakMap<Element, (choice: string) => void>()

function syncKinds(root: Element) {
  for (const li of root.querySelectorAll<HTMLElement>('ul[data-type="taskList"] > li')) {
    const choice = li.parentElement?.dataset.choice ?? ''
    if ((li.dataset.choice ?? '') !== choice) setKind.get(li)?.(choice)
  }
  for (const list of root.querySelectorAll('ul[data-type="taskList"][data-choice="one"]')) syncTabStop(list)
}

/**
 * taskItem{checked} with a plain check box, a radio button in a choose-one
 * list. Unlike TipTap's view, toggling
 * never moves focus (TipTap refocuses the text a frame later, which races
 * with the next key); click toggles here, the keys are handled in keys.ts.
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
        box.setAttribute('aria-label', label(n, !!li.dataset.choice))
        markLocked(box, !canTick(editor))
      }
      sync(node)
      setKind.set(li, (choice) => {
        if (choice) li.dataset.choice = choice
        else delete li.dataset.choice
        const one = choice === 'one'
        box.type = one ? 'radio' : 'checkbox'
        if (one) {
          // The list is a radio group, which has no list items.
          li.setAttribute('role', 'none')
        } else {
          li.removeAttribute('role')
          box.removeAttribute('tabindex')
        }
        sync(current)
      })
      // Keep the text selection where it is when pointing at the box.
      box.addEventListener('mousedown', (e) => e.preventDefault())
      box.addEventListener('change', () => {
        const pos = getPos()
        if (!canTick(editor) || typeof pos !== 'number') {
          box.checked = !!current.attrs.checked
          return
        }
        tick(editor, pos, box.checked)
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

  addProseMirrorPlugins() {
    return [
      new Plugin({
        key: new PluginKey('choiceItems'),
        view: (view) => {
          syncKinds(view.dom)
          return {
            update: (v, prev) => {
              if (v.state.doc !== prev.doc) syncKinds(v.dom)
            },
          }
        },
      }),
    ]
  },
})
