import { Editor } from '@tiptap/core'
import { afterEach, expect, it } from 'vitest'
import { docToEditor } from './mapping'
import { schemaExtensions } from './schema'
import { allDecorations, codeHighlightKey } from './schema/codeBlock'

let editor: Editor | undefined
afterEach(() => editor?.destroy())

const spans = (e: Editor) =>
  codeHighlightKey
    .getState(e.state)!
    .find()
    .map((d) => [d.from, d.to, (d as unknown as { type: { attrs: { class: string } } }).type.attrs.class])

it('keeps highlighting equal to a full recompute while code is edited', () => {
  const code = (lang: string, text: string) => ({ type: 'codeBlock', attrs: { language: lang }, content: [{ type: 'text', text }] })
  editor = new Editor({
    element: document.createElement('div'),
    extensions: schemaExtensions(),
    content: docToEditor({
      schemaVersion: 1,
      content: [code('go', 'func a() int { return 1 }'), { type: 'paragraph', content: [{ type: 'text', text: 'x' }] }, code('typescript', 'const n = 2')],
    }),
  })
  const e = editor
  expect(spans(e).length).toBeGreaterThan(3)
  // Type into the first block, then the paragraph, then change the second block's language.
  e.chain().setTextSelection(3).insertContent('var ').run()
  e.chain().setTextSelection(e.state.doc.content.size - 3).insertContent(' // 3').run()
  const second = e.state.doc.content.size - e.state.doc.lastChild!.nodeSize
  e.view.dispatch(e.state.tr.setNodeMarkup(second, undefined, { ...e.state.doc.lastChild!.attrs, language: 'go' }))
  const fresh = allDecorations(e.state.doc)
    .find()
    .map((d) => [d.from, d.to, (d as unknown as { type: { attrs: { class: string } } }).type.attrs.class])
  const sort = (xs: unknown[][]) => [...xs].sort((a, b) => (a[0] as number) - (b[0] as number) || (a[1] as number) - (b[1] as number))
  expect(sort(spans(e))).toEqual(sort(fresh))
})
