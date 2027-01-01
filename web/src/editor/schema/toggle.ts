import { Extension, Node, mergeAttributes, type Editor } from '@tiptap/core'
import { TextSelection } from '@tiptap/pm/state'
import { ONE_LINE } from './text'

declare module '@tiptap/core' {
  interface Storage {
    toggle: ToggleStorage
  }
}

export interface ToggleStorage {
  /** Ids of toggles shown open. Open state is view-only; it is not part of the doc. */
  open: Set<string>
}

/** Opens or closes toggles, by id, and has them drawn again: a transaction that changes nothing tells their views. */
export function setTogglesOpen(editor: Editor, ids: string[], open: boolean) {
  const shown = editor.storage.toggle.open
  for (const id of ids) {
    if (open) shown.add(id)
    else shown.delete(id)
  }
  editor.view.dispatch(editor.state.tr)
}

/** toggle: a summary line, then blocks shown only while open. Collapsed by default. */
export const Toggle = Node.create({
  name: 'toggle',
  group: 'block',
  content: 'toggleSummary block*',
  defining: true,

  addStorage(): ToggleStorage {
    return { open: new Set() }
  },

  parseHTML() {
    return [{ tag: 'div[data-toggle]' }]
  },

  renderHTML({ HTMLAttributes }) {
    return ['div', mergeAttributes(HTMLAttributes, { 'data-toggle': '' }), 0]
  },
})

/** toggleSummary: the toggle's one-line title. */
export const ToggleSummary = Node.create({
  name: 'toggleSummary',
  content: ONE_LINE,
  defining: true,

  parseHTML() {
    return [{ tag: 'div[data-toggle-summary]' }]
  },

  renderHTML({ HTMLAttributes }) {
    return ['div', mergeAttributes(HTMLAttributes, { 'data-toggle-summary': '' }), 0]
  },
})

/** Keys inside a toggle summary: Enter opens the toggle into its body, Backspace on an empty one unwraps it. */
export const ToggleKeys = Extension.create({
  name: 'toggleKeys',
  priority: 200,

  addKeyboardShortcuts() {
    return {
      Enter: ({ editor }) => {
        const { $from, empty } = editor.state.selection
        if (!empty || $from.parent.type.name !== 'toggleSummary') return false
        const toggle = $from.node($from.depth - 1)
        const id = toggle.attrs.id as string | null
        if (id) editor.storage.toggle.open.add(id)
        const at = $from.after()
        const tr = editor.state.tr.insert(at, editor.schema.nodes.paragraph.create())
        tr.setSelection(TextSelection.create(tr.doc, at + 1)).scrollIntoView()
        editor.view.dispatch(tr)
        return true
      },
      'Shift-Enter': ({ editor }) => editor.state.selection.$from.parent.type.name === 'toggleSummary',
      Backspace: ({ editor }) => {
        const { $from, empty } = editor.state.selection
        if (!empty || $from.parent.type.name !== 'toggleSummary' || $from.parentOffset > 0) return false
        const toggle = $from.node($from.depth - 1)
        if (toggle.childCount > 1 || $from.parent.content.size > 0) return true
        const pos = $from.before($from.depth - 1)
        const tr = editor.state.tr.replaceWith(pos, pos + toggle.nodeSize, editor.schema.nodes.paragraph.create())
        tr.setSelection(TextSelection.create(tr.doc, pos + 1))
        editor.view.dispatch(tr)
        return true
      },
    }
  },
})
