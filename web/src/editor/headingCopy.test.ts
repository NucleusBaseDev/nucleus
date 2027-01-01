// @vitest-environment jsdom
import { Editor } from '@tiptap/core'
import { afterEach, expect, it, vi } from 'vitest'
import { HeadingCopy, setCopyHeading } from './headingCopy'
import { docToEditor, editorToDoc } from './mapping'
import { schemaExtensions } from './schema'
import type { DocNode } from './schema/model'

let editor: Editor | undefined
afterEach(() => editor?.destroy())

const id = (n: number) => `019a0000-0000-7000-8000-${String(n).padStart(12, '0')}`
const heading = (n: number, text: string): DocNode => ({ type: 'heading', attrs: { id: id(n), level: 2 }, content: [{ type: 'text', text }] })
const doc = { schemaVersion: 1, content: [heading(1, 'One'), { type: 'callout', attrs: { id: id(2), type: 'NOTE' }, content: [heading(3, 'Two')] }] }

function make(editable = false) {
  editor = new Editor({ element: document.createElement('div'), extensions: [...schemaExtensions(), HeadingCopy], content: docToEditor(doc), editable })
  return editor
}
const buttons = (e: Editor) => [...e.view.dom.querySelectorAll('button')]

it('gives each heading a button that hands over its id and words, and leaves the document as it is', () => {
  const e = make()
  expect(buttons(e)).toHaveLength(0)
  const copy = vi.fn()
  setCopyHeading(e, copy)
  expect(buttons(e).map((b) => b.getAttribute('aria-description'))).toEqual(['One', 'Two'])
  buttons(e)[1].click()
  expect(copy).toHaveBeenCalledExactlyOnceWith({ id: id(3), level: 2, text: 'Two' })
  expect(e.view.dom.querySelector('h2 button')).toBeNull()
  expect(editorToDoc(e.getJSON())).toEqual(doc)
  setCopyHeading(e, undefined)
  expect(buttons(e)).toHaveLength(0)
})

it('has them only while reading, and with the words of now', () => {
  const e = make(true)
  const copy = vi.fn()
  setCopyHeading(e, copy)
  expect(buttons(e)).toHaveLength(0)
  e.commands.insertContentAt(4, ' more')
  e.setEditable(false)
  buttons(e)[0].click()
  expect(copy).toHaveBeenCalledWith({ id: id(1), level: 2, text: 'One more' })
  e.setEditable(true)
  expect(buttons(e)).toHaveLength(0)
})
