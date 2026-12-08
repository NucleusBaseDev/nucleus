import { Editor } from '@tiptap/core'
import { TextSelection } from '@tiptap/pm/state'
import { afterEach, expect, it } from 'vitest'
import { EditorKeys } from './keys'
import { schemaExtensions } from './schema'

let editor: Editor | undefined
afterEach(() => editor?.destroy())

// FEN-39: Firefox can report a click below the last paragraph as a cursor
// in the editor element itself; typing there must continue the paragraph.
it('moves a cursor between blocks into the nearest text block', () => {
  editor = new Editor({ element: document.createElement('div'), extensions: [...schemaExtensions(), EditorKeys], content: '<p>body</p>' })
  const end = editor.state.doc.content.size
  editor.view.dispatch(editor.state.tr.setSelection(TextSelection.create(editor.state.doc, end)))
  expect(editor.state.selection.from).toBe(end - 1)
  editor.commands.insertContent('!')
  expect(editor.getJSON().content).toHaveLength(1)
  expect(editor.getText()).toBe('body!')
})
