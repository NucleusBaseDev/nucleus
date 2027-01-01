import { Editor, type JSONContent } from '@tiptap/core'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { subscribeAnnouncer } from '../ui/announce'
import { ChoiceCounts, editorChoices, watchChoices } from './choices'
import { EditorKeys } from './keys'
import { docToEditor, editorToDoc } from './mapping'
import { treeHTML } from './paste'
import { schemaExtensions } from './schema'
import { choicesIn } from './schema/choices'
import type { Choice, Doc, DocNode } from './schema/model'
import { setTicks } from './schema/taskItem'
import { filterSlashItems } from './slash'

let editor: Editor
const said: string[] = []
let quiet: () => void
beforeEach(() => {
  said.length = 0
  quiet = subscribeAnnouncer((text, how) => said.push(`${how}: ${text}`))
})
afterEach(() => {
  quiet()
  editor.destroy()
})

const item = (text: string, checked = false, nested?: DocNode): DocNode => ({
  type: 'taskItem', attrs: { checked }, content: [{ type: 'paragraph', content: [{ type: 'text', text }] }, ...(nested ? [nested] : [])],
})
const list = (choice: Choice | undefined, ...items: DocNode[]): DocNode => ({ type: 'taskList', ...(choice ? { attrs: { choice } } : {}), content: items })
const tree = (...content: DocNode[]): Doc => ({ schemaVersion: 1, content })

function open(...content: DocNode[]) {
  const element = document.createElement('div')
  document.body.append(element)
  editor = new Editor({ element, extensions: [...schemaExtensions(), EditorKeys, ChoiceCounts], content: docToEditor(tree(...content)) })
}

const boxes = () => [...editor.view.dom.querySelectorAll<HTMLInputElement>('li input')]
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

const heading = (text: string): DocNode => ({ type: 'heading', attrs: { level: 2 }, content: [{ type: 'text', text }] })
const press = (key: string) => document.activeElement!.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true }))

describe('a choose-one list by keyboard', () => {
  const stops = () => boxes().map((b) => b.tabIndex)

  it('is a radio group with one Tab stop: its choice, or the first item', () => {
    open(list('one', item('Red'), item('Blue')), list('any', item('Bell')))
    const group = editor.view.dom.querySelector('[role="radiogroup"]')!
    expect(group.getAttribute('aria-label')).toBe('Choose one')
    expect(boxes().map((b) => b.type)).toEqual(['radio', 'radio', 'checkbox'])
    expect(stops()).toEqual([0, -1, 0])
    box('Blue').click()
    expect(stops()).toEqual([-1, 0, 0])
  })

  it('moves and chooses with the arrow keys, round its ends, past a nested list', () => {
    open(list('one', item('Red', true, list(undefined, item('mix'))), item('Blue'), item('Green')))
    box('Redmix').focus()
    for (const [key, text] of [['ArrowDown', 'Blue'], ['ArrowRight', 'Green'], ['ArrowDown', 'Red'], ['ArrowUp', 'Green'], ['ArrowLeft', 'Blue']]) {
      press(key)
      expect(chosen()).toEqual([text])
      expect(document.activeElement).toBe(boxes().find((b) => b.checked))
    }
  })

  it('only moves for a reader who cannot choose', () => {
    open(list('one', item('Red', true), item('Blue')))
    setTicks(editor, false)
    box('Red').focus()
    press('ArrowDown')
    expect(document.activeElement).toBe(box('Blue'))
    expect(chosen()).toEqual(['Red'])
    press(' ')
    expect(chosen()).toEqual(['Red'])
  })
})

it('shows a choose-one list that holds two choices as it is, until the next one', () => {
  open(list('one', item('Red', true), item('Blue', true), item('Green')))
  expect(chosen()).toEqual(['Red', 'Blue'])
  expect(editor.view.dom.querySelector('ul')!.dataset.choiceCount).toBe('2 chosen, pick one')
  box('Green').click()
  expect(chosen()).toEqual(['Green'])
})

describe('the count', () => {
  const counts = () => [...editor.view.dom.querySelectorAll<HTMLElement>('[data-choice-count]')].map((el) => [el.tagName, el.dataset.choiceCount])

  it('is beside the heading above the list, else on the list, for its own items only', () => {
    open(heading('Base'), list('one', item('Red'), item('Blue')), list('any', item('Bell', true, list('any', item('Loud'), item('Soft', true))), item('Rack', true)), heading('To do'), list(undefined, item('sweep', true)))
    expect(counts()).toEqual([['H2', 'None chosen, pick one'], ['UL', '2 of 2 chosen'], ['UL', '1 of 2 chosen']])
    expect([...editor.view.dom.querySelectorAll('ul[aria-description]')].map((el) => el.getAttribute('aria-description')))
      .toEqual(['None chosen, pick one', '2 of 2 chosen', '1 of 2 chosen'])
  })

  it('follows each tick and undo, and says politely when a tick changed it', () => {
    open(heading('Base'), list('one', item('Red'), item('Blue')), list('any', item('Bell'), item('Rack')), list(undefined, item('sweep')))
    box('Red').click()
    box('Blue').click()
    box('Rack').click()
    box('sweep').click()
    expect(counts()).toEqual([['H2', '1 chosen, pick one'], ['UL', '1 of 2 chosen']])
    expect(said).toEqual(['polite: 1 chosen, pick one', 'polite: 1 of 2 chosen'])
  })

  it('is no part of the text, or of a copy of it', () => {
    open(heading('Base'), list('any', item('Bell', true)))
    expect(JSON.stringify(editor.getJSON())).not.toContain('chosen')
    expect(treeHTML(editor.state, editorToDoc(editor.getJSON()))).not.toContain('chosen')
  })
})

describe('the / menu', () => {
  const run = (query: string) => {
    const found = filterSlashItems(query, editor.state)
    found[0].run(editor)
  }
  const ids = () => filterSlashItems('', editor.state).map((i) => i.id).filter((i) => ['taskList', 'chooseAny', 'chooseOne'].includes(i))
  const lists = () => editorToDoc(editor.getJSON()).content.filter((n) => n.type === 'taskList').map((n) => [n.attrs!.choice, n.content!.length])

  it('turns a check list into a choice list and back, and keeps its ticks', () => {
    open(list(undefined, item('Red', true), item('Blue', true)))
    editor.commands.setTextSelection(4)
    expect(ids()).toEqual(['chooseAny', 'chooseOne'])
    run('choose any')
    expect(lists()).toEqual([['any', 2]])
    expect(chosen()).toEqual(['Red', 'Blue'])
    expect(ids()).toEqual(['taskList', 'chooseOne'])
    run('check')
    expect(lists()).toEqual([[undefined, 2]])
    expect(boxes()[0].type).toBe('checkbox')
  })

  it('keeps one choice when a list becomes choose-one', () => {
    open(list('any', item('Red', true), item('Blue', true)))
    editor.commands.setTextSelection(4)
    run('choose one')
    expect(lists()).toEqual([['one', 2]])
    expect(chosen()).toEqual(['Red'])
    editor.commands.undo()
    expect(chosen()).toEqual(['Red', 'Blue'])
  })

  it('starts a choice list of its own below another list', () => {
    open(list(undefined, item('sweep')), { type: 'paragraph', content: [{ type: 'text', text: 'Red' }] })
    editor.commands.setTextSelection(editor.state.doc.content.size - 2)
    run('choose one')
    expect(lists()).toEqual([[undefined, 1], ['one', 1]])
  })

  it('leaves a list to do for the Markdown shortcut', () => {
    open({ type: 'paragraph' })
    const view = editor.view
    for (const c of '[ ] ') {
      const { from, to } = view.state.selection
      if (!view.someProp('handleTextInput', (f) => f(view, from, to, c, () => view.state.tr.insertText(c, from, to)))) view.dispatch(view.state.tr.insertText(c, from, to))
    }
    expect(lists()).toEqual([[undefined, 1]])
  })
})

describe('the choices to compare', () => {
  it('are the same in the editor and in the saved tree, and follow options and ticks only', () => {
    const content = [heading('Base'), list('one', item('Red  one', true, list('any', item('mix', true))), item('Blue')), list(undefined, item('sweep'))]
    open(...content)
    expect(editorChoices(editor)).toBe(choicesIn(content))
    expect(choicesIn(editorToDoc(editor.getJSON()).content)).toBe(choicesIn(content))
    const onChoices = vi.fn()
    const stop = watchChoices(editor, onChoices)
    expect(onChoices).toHaveBeenCalledExactlyOnceWith(choicesIn(content))
    editor.commands.insertContentAt(1, 'The ')
    box('sweep').click()
    expect(onChoices).toHaveBeenCalledOnce()
    box('Blue').click()
    expect(onChoices).toHaveBeenCalledTimes(2)
    editor.commands.undo()
    expect(onChoices).toHaveBeenLastCalledWith(choicesIn(content))
    stop()
  })

  it('are none without a choice list', () => {
    open(list(undefined, item('sweep')))
    expect(editorChoices(editor)).toBeNull()
  })
})
