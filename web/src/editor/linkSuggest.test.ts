import { Editor } from '@tiptap/core'
import { TextSelection } from '@tiptap/pm/state'
import { afterEach, describe, expect, it } from 'vitest'
import type { FindSuggestions, LinkSuggestion } from './links'
import { followsQuery, LinkSuggestions, setSuggestionFinder, suggestKey, triggerAtEnd } from './linkSuggest'
import { schemaExtensions } from './schema'
import { SlashCommand, slashKey } from './slash'

let editor: Editor | undefined
afterEach(() => editor?.destroy())

const page = (id: string, name: string): LinkSuggestion => ({ kind: 'page', page: { id, name, path: 'Home' } })
const issue = (id: string, key: string, title: string): LinkSuggestion => ({
  kind: 'issue',
  issue: { id, key, title, category: 'unstarted', statusName: 'Todo', projectName: 'Web' },
})
const PAGES = [page('p1', 'Design notes'), page('p2', 'Design now'), page('p3', 'Plan')]
const ISSUES = [issue('i1', 'WEB-1', 'Paint'), issue('i2', 'WEB-2', 'Sand')]
const words = (it: LinkSuggestion) => (it.kind === 'page' ? it.page.name : `${it.issue.key} ${it.issue.title}`).toLowerCase()
const find: FindSuggestions = (kind, query) => (kind === 'page' ? PAGES : ISSUES).filter((it) => words(it).includes(query.trim().toLowerCase()))

function make(content = '<p></p>', finder: FindSuggestions = find) {
  const e = new Editor({ element: document.createElement('div'), extensions: [...schemaExtensions(), SlashCommand.configure({ links: true }), LinkSuggestions], content })
  setSuggestionFinder(e, finder)
  e.view.dispatch(e.state.tr.setSelection(TextSelection.atEnd(e.state.doc)))
  editor = e
  return e
}

/** Types text the way the browser reports it: each character, or all at once as a soft keyboard may. */
function type(e: Editor, text: string, chunks = [...text]) {
  for (const chunk of chunks) {
    const { from, to } = e.state.selection
    const insert = () => e.state.tr.insertText(chunk, from, to)
    if (!e.view.someProp('handleTextInput', (f) => f(e.view, from, to, chunk, insert))) e.view.dispatch(insert())
  }
}

const press = (e: Editor, key: string) => !!e.view.someProp('handleKeyDown', (f) => f(e.view, new KeyboardEvent('keydown', { key })))
const open = (e: Editor) => {
  const s = suggestKey.getState(e.state)!
  return s.active ? `${s.kind}:${s.query}` : null
}
const inline = (e: Editor) => e.getJSON().content![0].content

describe('what opens a list', () => {
  it.each(['[[', 'see [[', 'word[['])('%s suggests pages', (text) => expect(triggerAtEnd(text)).toBe('page'))
  it.each(['@', 'see @', 'line\n@', '(@', '[@', '{@', '"@', '“@', '‘@'])('%s suggests issues', (text) => expect(triggerAtEnd(text)).toBe('issue'))
  it.each(['ana@', '7@', 'a.@', 'a_@', 'a-@', '@@', '\uFFFC@', '[', '[[[', '@a', '[[a'])('%s opens nothing', (text) => expect(triggerAtEnd(text)).toBeNull())
})

it('follows a query with spaces until it can name nothing', () => {
  expect(followsQuery('page', 'design no')).toBe(true)
  expect(followsQuery('issue', ' at noon')).toBe(false)
  expect(followsQuery('page', 'design]]')).toBe(false)
  expect(followsQuery('page', 'x'.repeat(61))).toBe(false)
})

describe('typing', () => {
  it('narrows the list, and Enter puts the link and a space in place of what was typed', () => {
    const e = make()
    type(e, 'See [[design no')
    expect(open(e)).toBe('page:design no')
    press(e, 'ArrowDown')
    expect(press(e, 'Enter')).toBe(true)
    expect(inline(e)).toEqual([
      { type: 'text', text: 'See ' },
      { type: 'pageLink', attrs: { pageId: 'p2', text: 'Design now' } },
      { type: 'text', text: ' ' },
    ])
    expect(open(e)).toBeNull()
  })

  it('brings the typed text back on undo', () => {
    const e = make()
    type(e, '@web-2')
    press(e, 'Tab')
    expect(inline(e)![0]).toMatchObject({ type: 'issueRef', attrs: { issueId: 'i2', text: 'WEB-2' } })
    e.commands.undo()
    expect(e.getText()).toBe('@web-2')
    expect(open(e)).toBeNull()
  })

  it('opens when a soft keyboard sends the space and the @ together', () => {
    const e = make('<p>see</p>')
    type(e, ' @', [' @'])
    expect(open(e)).toBe('issue:')
  })

  it('leaves an email address, pasted text and inserted text alone', () => {
    const e = make()
    type(e, 'ana@web.example')
    expect(open(e)).toBeNull()
    e.commands.insertContent(' @')
    expect(open(e)).toBeNull()
    e.view.pasteText(' [[', new Event('paste') as ClipboardEvent)
    expect(open(e)).toBeNull()
  })

  it('leaves the keys alone when nothing matches, and matches again after deleting', () => {
    const e = make()
    type(e, '@webx')
    expect(press(e, 'Escape')).toBe(false)
    e.commands.deleteRange({ from: e.state.selection.from - 1, to: e.state.selection.from })
    expect(open(e)).toBe('issue:web')
    expect(press(e, 'Enter')).toBe(true)
  })

  it('stays closed after Escape, and after the closing brackets', () => {
    const e = make()
    type(e, '[[de')
    expect(press(e, 'Escape')).toBe(true)
    type(e, 's')
    expect(open(e)).toBeNull()
    expect(e.getText()).toBe('[[des')
    type(e, ' [[Plan]]')
    expect(open(e)).toBeNull()
  })

  it('leaves the Enter that confirms composed characters to the input method', () => {
    const e = make()
    type(e, '@we')
    const enter = (init: KeyboardEventInit) => e.view.someProp('handleDOMEvents', (h) => h.keydown?.call(null as never, e.view, new KeyboardEvent('keydown', { key: 'Enter', cancelable: true, ...init })))
    expect(enter({ isComposing: true, keyCode: 229 })).toBeFalsy()
    // Safari ends the composition before this key.
    expect(enter({ keyCode: 229 })).toBeFalsy()
    expect(open(e)).toBe('issue:we')
    expect(enter({ keyCode: 13 })).toBe(true)
    expect(open(e)).toBeNull()
  })

  it('makes a new line on Enter when nothing matches', () => {
    const e = make()
    type(e, '@zzz')
    press(e, 'Enter')
    expect(e.getJSON().content).toHaveLength(2)
  })

  it('takes only Escape while the titles load', () => {
    const e = make('<p></p>', () => undefined)
    type(e, '@we')
    press(e, 'Enter')
    expect(e.getJSON().content).toHaveLength(2)
    e.commands.setContent('<p></p>')
    type(e, '@we')
    expect(press(e, 'Escape')).toBe(true)
    expect(open(e)).toBeNull()
  })

  it('starts in no code', () => {
    const block = make('<pre><code>x </code></pre>')
    type(block, '@')
    type(block, '[[')
    expect(open(block)).toBeNull()
    block.destroy()
    const e = make('<p>a <code>b </code></p>')
    type(e, '@')
    expect(open(e)).toBeNull()
  })

  it('is never open together with the / menu', () => {
    const e = make()
    const slash = () => slashKey.getState(e.state)!.active
    type(e, '/@')
    expect(slash() && open(e) !== null).toBe(false)
    e.commands.setContent('<p></p>')
    type(e, '@zzz /')
    expect(slash()).toBe(true)
    expect(open(e)).toBeNull()
  })
})
