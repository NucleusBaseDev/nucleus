import { Editor } from '@tiptap/core'
import { TextSelection } from '@tiptap/pm/state'
import { afterEach, describe, expect, it } from 'vitest'
import { docToEditor, editorToDoc } from './mapping'
import { schemaExtensions } from './schema'
import { BLOCK_ID_RE, type Doc, type DocNode } from './schema/model'

// jsdom has no ClipboardEvent; pasteHTML only needs the type to exist.
globalThis.ClipboardEvent ??= class extends Event {
  clipboardData = null
} as unknown as typeof ClipboardEvent

let editor: Editor | undefined
afterEach(() => editor?.destroy())

const A = '019a0000-0000-7000-8000-00000000000a'
const B = '019a0000-0000-7000-8000-00000000000b'

function make(doc: Doc): Editor {
  editor = new Editor({ element: document.createElement('div'), extensions: schemaExtensions(), content: docToEditor(doc) })
  return editor
}

function ids(e: Editor): string[] {
  const out: string[] = []
  const walk = (nodes: DocNode[] | undefined) =>
    nodes?.forEach((n) => {
      if (n.attrs && 'id' in n.attrs) out.push(n.attrs.id as string)
      walk(n.content)
    })
  walk(editorToDoc(e.getJSON()).content)
  return out
}

function expectUniqueV7(list: string[]) {
  for (const id of list) expect(id).toMatch(BLOCK_ID_RE)
  expect(new Set(list).size).toBe(list.length)
}

const para = (id: string, text: string): DocNode => ({ type: 'paragraph', attrs: { id }, content: [{ type: 'text', text }] })

describe('block ids', () => {
  it('gives the second half of a split paragraph a fresh id', () => {
    const e = make({ schemaVersion: 1, content: [para(A, 'hello world')] })
    e.chain().setTextSelection(7).splitBlock().run()
    const got = ids(e)
    expect(got).toHaveLength(2)
    expect(got[0]).toBe(A)
    expectUniqueV7(got)
  })

  it('gives a new list item a fresh id on Enter', () => {
    const e = make({
      schemaVersion: 1,
      content: [{ type: 'bulletList', attrs: { id: A }, content: [{ type: 'listItem', attrs: { id: B }, content: [para('019a0000-0000-7000-8000-00000000000c', 'item')] }] }],
    })
    e.chain().setTextSelection(e.state.doc.content.size - 3).splitListItem('listItem').run()
    const got = ids(e)
    expect(got).toHaveLength(5)
    expectUniqueV7(got)
  })

  it('re-issues duplicate ids in the same dispatch', () => {
    const e = make({ schemaVersion: 1, content: [para(A, 'one')] })
    let dispatches = 0
    e.on('transaction', () => dispatches++)
    e.commands.insertContentAt(e.state.doc.content.size, para(A, 'copy'))
    expect(dispatches).toBe(1)
    const got = ids(e)
    expect(got[0]).toBe(A)
    expectUniqueV7(got)
  })

  it('gives pasted blocks fresh ids, even when copied from this page', () => {
    const e = make({ schemaVersion: 1, content: [para(A, 'one'), para(B, 'two')] })
    const html = e.getHTML()
    const end = e.state.doc.content.size
    e.view.dispatch(e.state.tr.setSelection(TextSelection.create(e.state.doc, end - 1)))
    e.view.pasteHTML(html)
    const got = ids(e)
    expect(got.length).toBeGreaterThanOrEqual(3)
    expect(got.slice(0, 2)).toEqual([A, B])
    expectUniqueV7(got)
  })

  it('pastes an HTML block as HTML with a fresh id and exact source', () => {
    const source = '<script>run()</script>\n\n'
    const e = make({ schemaVersion: 1, content: [{ type: 'htmlBlock', attrs: { id: A }, content: [{ type: 'text', text: source }] }, para(B, 'after')] })
    const html = e.getHTML().match(/<pre[^>]*>[\s\S]*?<\/pre>/)![0]
    e.commands.setTextSelection(e.state.doc.content.size - 1)
    // A copied node selection carries ProseMirror's closed-slice metadata.
    e.view.pasteHTML(html.replace('<pre ', '<pre data-pm-slice="0 0 []" '))
    const blocks = editorToDoc(e.getJSON()).content.filter((n) => n.type === 'htmlBlock')
    expect(blocks).toHaveLength(2)
    expect(blocks.map((n) => n.content?.[0].text)).toEqual([source, source])
    expect(blocks[0].attrs?.id).toBe(A)
    expect(blocks[1].attrs?.id).not.toBe(A)
    expectUniqueV7(ids(e))
  })

  it('replaces ids that are not UUIDv7', () => {
    const e = make({ schemaVersion: 1, content: [para('not-an-id', 'x')] })
    expectUniqueV7(ids(e))
  })

  it('drops marks the doc does not allow on hard breaks', () => {
    const e = make({ schemaVersion: 1, content: [para(A, 'bold')] })
    e.chain().selectAll().setMark('bold').setTextSelection(5).setHardBreak().run()
    const p = editorToDoc(e.getJSON()).content[0]
    const br = p.content!.find((n) => n.type === 'hardBreak')!
    expect(br.marks).toBeUndefined()
  })

  it('keeps the id on the original when a copy is inserted above it', () => {
    const e = make({ schemaVersion: 1, content: [para(A, 'one'), para(B, 'two')] })
    // A copy of "two" (same id) inserted at the top, above the original.
    e.commands.insertContentAt(0, para(B, 'copy of two'))
    const out = editorToDoc(e.getJSON()).content
    expect(out.map((n) => n.content?.[0].text)).toEqual(['copy of two', 'one', 'two'])
    expect(out[2].attrs!.id).toBe(B)
    expect(out[1].attrs!.id).toBe(A)
    expect(out[0].attrs!.id).not.toBe(B)
    expectUniqueV7(ids(e))
  })

  it('leaves page and issue chips with only the marks the doc allows', () => {
    const e = make({
      schemaVersion: 1,
      content: [
        {
          type: 'paragraph',
          attrs: { id: A },
          content: [
            { type: 'text', text: 'see ' },
            { type: 'pageLink', attrs: { pageId: '019a0000-0000-7000-8000-0000000000a1', text: 'Page' } },
            { type: 'text', text: ' and ' },
            { type: 'issueRef', attrs: { issueId: '019a0000-0000-7000-8000-000000000007', text: 'ENG-7' } },
          ],
        },
      ],
    })
    e.chain().selectAll().setMark('bold').setMark('code').setMark('link', { href: 'https://example.com', title: '' }).run()
    const inline = editorToDoc(e.getJSON()).content[0].content!
    for (const chip of inline.filter((n) => n.type === 'pageLink' || n.type === 'issueRef')) {
      expect(chip.marks).toEqual([{ type: 'bold' }])
    }
    expect(inline.find((n) => n.type === 'text')!.marks!.map((m) => m.type)).toEqual(['link', 'bold', 'code'])
  })
})
