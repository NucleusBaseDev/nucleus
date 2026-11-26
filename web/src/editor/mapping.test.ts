import { Editor } from '@tiptap/core'
import { afterEach, describe, expect, it } from 'vitest'
import { docToEditor, editorToDoc, loadableDoc } from './mapping'
import { schemaExtensions } from './schema'
import { BLOCK_ID_RE, type Doc, type DocNode } from './schema/model'

// The story 3 golden corpus: every block, inline and mark type.
const corpus = import.meta.glob<Doc>(['../../../testdata/corpus/*.json', '../../../testdata/corpus/agent/*.json'], {
  eager: true,
  import: 'default',
})

let editors: Editor[] = []
afterEach(() => {
  editors.forEach((e) => e.destroy())
  editors = []
})

function load(doc: Doc): Editor {
  const editor = new Editor({ element: document.createElement('div'), extensions: schemaExtensions(), content: docToEditor(doc) })
  editors.push(editor)
  return editor
}

function blocks(nodes: DocNode[] | undefined, out: DocNode[] = []): DocNode[] {
  for (const n of nodes ?? []) {
    if (n.attrs && 'id' in n.attrs) out.push(n)
    blocks(n.content, out)
  }
  return out
}

describe('doc <-> editor JSON', () => {
  it('finds the corpus', () => {
    expect(Object.keys(corpus).length).toBeGreaterThan(20)
  })

  for (const [path, doc] of Object.entries(corpus)) {
    it(`loads and reads back ${path.replace(/^.*corpus\//, '')} unchanged`, () => {
      const input = { schemaVersion: 1, content: docToEditor(doc).content } as Doc
      const editor = load(input)
      expect(editorToDoc(editor.getJSON())).toEqual(input)
    })
  }

  it('assigns a UUIDv7 to every block of a tree without ids', () => {
    const editor = load(corpus['../../../testdata/corpus/lists.json'])
    const ids = blocks(editorToDoc(editor.getJSON()).content).map((b) => b.attrs!.id as string)
    expect(ids.length).toBeGreaterThan(3)
    for (const id of ids) expect(id).toMatch(BLOCK_ID_RE)
    expect(new Set(ids).size).toBe(ids.length)
  })

  it('keeps valid ids and replaces duplicate ones', () => {
    const id = '019a0000-0000-7000-8000-000000000001'
    const doc: Doc = {
      schemaVersion: 1,
      content: [
        { type: 'paragraph', attrs: { id }, content: [{ type: 'text', text: 'a' }] },
        { type: 'paragraph', attrs: { id }, content: [{ type: 'text', text: 'b' }] },
      ],
    }
    const out = editorToDoc(load(doc).getJSON()).content
    expect(out[0].attrs!.id).toBe(id)
    expect(out[1].attrs!.id).not.toBe(id)
    expect(out[1].attrs!.id).toMatch(BLOCK_ID_RE)
  })

  it('rejects trees the schema cannot hold', () => {
    const p = { type: 'paragraph', content: [{ type: 'text', text: 'x' }] }
    expect(loadableDoc({ schemaVersion: 1, content: [{ type: 'mystery' }] })).toBeNull()
    expect(loadableDoc({ schemaVersion: 1, content: [{ type: 'listItem', content: [p] }] })).toBeNull()
    expect(loadableDoc({ schemaVersion: 1, content: [{ type: 'heading', attrs: { level: 1 }, content: [p] }] })).toBeNull()
    expect(loadableDoc({ schemaVersion: 1, content: [p] })).not.toBeNull()
  })

  it('normalizes a ragged table on load', () => {
    const t = (text: string) => ({ type: 'text', text })
    const doc = loadableDoc({
      schemaVersion: 1,
      content: [
        {
          type: 'table',
          content: [
            { type: 'tableRow', content: [{ type: 'tableCell', content: [t('a')] }] },
            { type: 'tableRow', content: [{ type: 'tableCell', content: [t('b')] }, { type: 'tableHeader', content: [t('c')] }] },
          ],
        },
      ],
    })!
    expect(doc.content[0].content!.map((r) => r.content!.map((c) => c.type))).toEqual([
      ['tableHeader', 'tableHeader'],
      ['tableCell', 'tableCell'],
    ])
  })
})
