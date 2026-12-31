import { Editor, type JSONContent } from '@tiptap/core'
import { afterEach, describe, expect, it } from 'vitest'
import { EditorKeys } from './keys'
import { docToEditor, editorToDoc } from './mapping'
import { treeHTML } from './paste'
import { schemaExtensions } from './schema'
import type { Choice, Doc, DocNode } from './schema/model'

let editor: Editor
afterEach(() => editor.destroy())

const item = (text: string, checked = false, nested?: DocNode): DocNode => ({
  type: 'taskItem', attrs: { checked }, content: [{ type: 'paragraph', content: [{ type: 'text', text }] }, ...(nested ? [nested] : [])],
})
const list = (choice: Choice | undefined, ...items: DocNode[]): DocNode => ({ type: 'taskList', ...(choice ? { attrs: { choice } } : {}), content: items })
const tree = (...content: DocNode[]): Doc => ({ schemaVersion: 1, content })

function open(...content: DocNode[]) {
  const element = document.createElement('div')
  document.body.append(element)
  editor = new Editor({ element, extensions: [...schemaExtensions(), EditorKeys], content: docToEditor(tree(...content)) })
}

const boxes = () => [...editor.view.dom.querySelectorAll<HTMLInputElement>('input[type="checkbox"]')]
const box = (text: string) => boxes().find((b) => b.getAttribute('aria-label')!.endsWith(`: ${text}`))!

/** The items ticked in the editor's document, by their text. */
function chosen(): string[] {
  const out: string[] = []
  editor.state.doc.descendants((n) => {
    if (n.type.name === 'taskItem' && n.attrs.checked) out.push(n.firstChild!.textContent)
  })
  return out
}

describe('a choose-one list', () => {
  it('lets a click take the place of the last choice, in one step', () => {
    open(list('one', item('Red', true), item('Blue')))
    let steps = 0
    editor.on('update', () => steps++)
    box('Blue').click()
    expect(chosen()).toEqual(['Blue'])
    expect(steps).toBe(1)
    expect(box('Red').checked).toBe(false)
    editor.commands.undo()
    expect(chosen()).toEqual(['Red'])
  })

  it('does the same with Space, which can also clear the choice', () => {
    open(list('one', item('Red', true), item('Blue')))
    const space = () => box('Blue').dispatchEvent(new KeyboardEvent('keydown', { key: ' ', bubbles: true, cancelable: true }))
    space()
    expect(chosen()).toEqual(['Blue'])
    space()
    expect(chosen()).toEqual([])
  })

  it('leaves other lists alone, one nested in an item included', () => {
    open(list('one', item('Red', true, list(undefined, item('mix', true))), item('Blue')), list('one', item('Bell', true)), list('any', item('Rack', true)))
    box('Blue').click()
    expect(chosen()).toEqual(['mix', 'Blue', 'Bell', 'Rack'])
  })

  it('keeps its choice when a ticked item is added to it', () => {
    open(list('one', item('Red', true), item('Blue')))
    editor.commands.insertContentAt(1, item('Green', true) as JSONContent)
    expect(chosen()).toEqual(['Red'])
    expect(boxes()).toHaveLength(3)
  })

  it('keeps one choice when two lists become one', () => {
    open(list('one', item('Red'), item('Blue', true)), list('one', item('Green', true)))
    editor.view.dispatch(editor.state.tr.join(editor.state.doc.firstChild!.nodeSize))
    expect(chosen()).toEqual(['Blue'])
  })
})

it('lets any number be ticked in a choose-any list', () => {
  open(list('any', item('Bell', true), item('Rack')))
  box('Rack').click()
  expect(chosen()).toEqual(['Bell', 'Rack'])
})

it('keeps the kind through a copy as HTML, and names no kind for things to do', () => {
  open(list('one', item('Red')), list('any', item('Bell')), list(undefined, item('sweep')))
  const html = treeHTML(editor.state, editorToDoc(editor.getJSON()))
  editor.commands.setContent(html)
  const lists = editorToDoc(editor.getJSON()).content
  expect(lists.map((l) => l.attrs!.choice)).toEqual(['one', 'any', undefined])
  expect('choice' in lists[2].attrs!).toBe(false)
})

it('names lists and items for what they are, also when the kind changes', () => {
  open(list('one', item('Red', true), item('Blue')), list(undefined, item('sweep')))
  const names = () => boxes().map((b) => b.getAttribute('aria-label'))
  expect(names()).toEqual(['Chosen: Red', 'Not chosen: Blue', 'To do: sweep'])
  expect(editor.view.dom.querySelector('ul[aria-label="Choose one"]')).not.toBeNull()
  editor.view.dispatch(editor.state.tr.setNodeAttribute(0, 'choice', null))
  expect(names()).toEqual(['Done: Red', 'To do: Blue', 'To do: sweep'])
})
