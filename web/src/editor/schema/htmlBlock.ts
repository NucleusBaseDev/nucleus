import { Node } from '@tiptap/core'
import { TextSelection } from '@tiptap/pm/state'

/** An HTML block stores source as plain document text; its view owns execution. */
export const HTMLBlock = Node.create({
  name: 'htmlBlock',
  group: 'block',
  content: 'text*',
  marks: '',
  code: true,
  defining: true,
  draggable: true,
  parseHTML() { return [{ tag: 'pre[data-html-block]', priority: 100, preserveWhitespace: 'full' }] },
  renderHTML() { return ['pre', { 'data-html-block': '' }, ['code', 0]] },
  addKeyboardShortcuts() {
    const exit = () => this.editor.commands.command(({ state, tr }) => {
      const { $head } = tr.selection
      if ($head.parent.type !== this.type) return false
      const after = $head.after()
      tr.insert(after, state.schema.nodes.paragraph.create())
      tr.setSelection(TextSelection.create(tr.doc, after + 1)).scrollIntoView()
      return true
    })
    return {
      'Mod-Enter': exit,
      ArrowDown: () => {
        const { $from, empty } = this.editor.state.selection
        if (!empty || $from.parent.type !== this.type || $from.parentOffset !== $from.parent.content.size || $from.depth !== 1 || $from.after() !== this.editor.state.doc.content.size) return false
        return exit()
      },
      Backspace: () => {
        const { $from, empty } = this.editor.state.selection
        if (!empty || $from.parent.type !== this.type || $from.parent.content.size !== 0) return false
        return this.editor.commands.setNode('paragraph')
      },
    }
  },
})
