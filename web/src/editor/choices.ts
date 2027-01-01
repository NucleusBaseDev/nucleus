import { Extension, type Editor } from '@tiptap/core'
import type { Node as PMNode } from '@tiptap/pm/model'
import { Plugin, PluginKey } from '@tiptap/pm/state'
import { Decoration, DecorationSet } from '@tiptap/pm/view'
import { choicesIn } from './schema/choices'
import type { DocNode } from './schema/model'
import { choiceOf, countWords } from './schema/taskList'

/** Puts each choice list's count beside the heading right above it, else above the list (prose.css). */
function counts(doc: PMNode): DecorationSet {
  const out: Decoration[] = []
  doc.descendants((node, pos, parent, index) => {
    if (choiceOf(node)) {
      const words = countWords(node)
      const before = index > 0 ? parent!.child(index - 1) : null
      const headed = before?.type.name === 'heading'
      if (headed) out.push(Decoration.node(pos - before.nodeSize, pos, { 'data-choice-count': words }))
      // Who moves through the choices by keyboard never comes past the heading.
      out.push(Decoration.node(pos, pos + node.nodeSize, { 'aria-description': words, ...(headed ? {} : { 'data-choice-count': words }) }))
    }
    return !node.isTextblock
  })
  return DecorationSet.create(doc, out)
}

const countsKey = new PluginKey<DecorationSet>('choiceCounts')

/** Shows how many items of each choice list are chosen. Only decorations: the count is no part of the text, its copies or its headings. */
export const ChoiceCounts = Extension.create({
  name: 'choiceCounts',
  addProseMirrorPlugins() {
    return [
      new Plugin<DecorationSet>({
        key: countsKey,
        state: {
          init: (_, state) => counts(state.doc),
          apply: (tr, held) => (tr.docChanged ? counts(tr.doc) : held),
        },
        props: { decorations: (state) => countsKey.getState(state) },
      }),
    ]
  },
})

/** The editor's choices as choicesIn() gives them for a tree. */
export function editorChoices(editor: Editor): string | null {
  const lists: DocNode[] = []
  editor.state.doc.descendants((node) => {
    if (choiceOf(node)) {
      lists.push(node.toJSON() as DocNode)
      return false
    }
    return !node.isTextblock
  })
  return choicesIn(lists)
}

/** Calls `onChoices` with the editor's choices now, and after each change to them. Returns what stops it. */
export function watchChoices(editor: Editor, onChoices: (choices: string | null) => void) {
  let last: string | null | undefined
  const read = () => {
    const now = editorChoices(editor)
    if (now === last) return
    last = now
    onChoices(now)
  }
  const onTransaction = ({ transaction }: { transaction: { docChanged: boolean } }) => {
    if (transaction.docChanged) read()
  }
  read()
  editor.on('transaction', onTransaction)
  return () => {
    editor.off('transaction', onTransaction)
  }
}
