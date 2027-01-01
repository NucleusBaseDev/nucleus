// @vitest-environment jsdom
import { Editor } from '@tiptap/core'
import { afterEach, beforeAll, expect, it, vi } from 'vitest'
import { docToEditor } from './mapping'
import { BLOCK_SHOWN, headingsOf, showBlock, watchOutline, type EditorOutline } from './outline'
import { schemaExtensions } from './schema'
import type { DocNode } from './schema/model'

let editor: Editor | undefined
beforeAll(() => {
  Element.prototype.scrollIntoView = vi.fn()
})
afterEach(() => editor?.destroy())

const id = (n: number) => `019a0000-0000-7000-8000-${String(n).padStart(12, '0')}`
const heading = (n: number, level: number, ...content: DocNode[]): DocNode => ({ type: 'heading', attrs: { id: id(n), level }, ...(content.length ? { content } : {}) })
const text = (value: string): DocNode => ({ type: 'text', text: value })
const toggle = (n: number, ...content: DocNode[]): DocNode => ({
  type: 'toggle', attrs: { id: id(n) }, content: [{ type: 'toggleSummary', attrs: { id: id(n + 50) }, content: [text('More')] }, ...content],
})

function make(...content: DocNode[]) {
  editor = new Editor({ element: document.createElement('div'), extensions: schemaExtensions(), content: docToEditor({ schemaVersion: 1, content }) })
  return editor
}

it('lists the headings in reading order, with the words of links and those in toggles', () => {
  const e = make(
    heading(1, 1, text('Start')),
    { type: 'paragraph', attrs: { id: id(2) }, content: [text('Not one')] },
    heading(3, 3, text('See '), { type: 'issueRef', attrs: { issueId: id(90), text: 'FEN-1' } }),
    toggle(4, heading(5, 2, text('Inside'))),
    heading(6, 2),
  )
  expect(headingsOf(e.state.doc)).toEqual([
    { id: id(1), level: 1, text: 'Start' },
    { id: id(3), level: 3, text: 'See FEN-1' },
    { id: id(5), level: 2, text: 'Inside' },
    { id: id(6), level: 2, text: 'Untitled heading' },
  ])
})

it('tells of the headings at the start and when one changes, not at other typing', () => {
  const e = make(heading(1, 2, text('One')), { type: 'paragraph', attrs: { id: id(2) }, content: [text('Body')] })
  const seen: string[][] = []
  const stop = watchOutline(e, (outline) => seen.push(outline.headings.map((h) => h.text)))
  e.commands.insertContentAt(6, '!')
  e.commands.insertContentAt(4, ' more')
  stop()
  e.commands.insertContentAt(1, 'Not seen ')
  expect(seen).toEqual([['One'], ['One more']])
})

it('finds the element of a heading once, and again when it is drawn anew', () => {
  const e = make(heading(1, 2, text('One')), heading(2, 2, text('Two')))
  document.body.append(e.view.dom)
  let outline!: EditorOutline
  const stop = watchOutline(e, (o) => (outline = o))
  const found = vi.spyOn(e.view, 'nodeDOM')
  const two = outline.elementOf(id(2))
  expect(two?.textContent).toBe('Two')
  expect(outline.elementOf(id(2))).toBe(two)
  expect(found).toHaveBeenCalledOnce()
  e.commands.setContent(docToEditor({ schemaVersion: 1, content: [heading(3, 1, text('New')), heading(2, 3, text('Two'))] }))
  expect(outline.elementOf(id(2))).not.toBe(two)
  expect(outline.elementOf(id(2))?.isConnected).toBe(true)
  expect(outline.elementOf(id(1))).toBeNull()
  stop()
  e.view.dom.remove()
})

it('opens every toggle around a block before it scrolls to it, and says which block it was', async () => {
  const e = make(toggle(1, toggle(2, heading(3, 2, text('Deep')))), toggle(4))
  const shown = new Promise<string>((resolve) => e.view.dom.addEventListener(BLOCK_SHOWN, (event) => resolve((event as CustomEvent<string>).detail)))
  showBlock(e, id(9))
  expect(e.storage.toggle.open.size).toBe(0)
  showBlock(e, id(3))
  expect([...e.storage.toggle.open].sort()).toEqual([id(1), id(2)])
  expect(await shown).toBe(id(3))
})
