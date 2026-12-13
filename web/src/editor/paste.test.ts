import { Editor } from '@tiptap/core'
import { AllSelection, TextSelection } from '@tiptap/pm/state'
import { afterEach, beforeAll, describe, expect, it } from 'vitest'
import { FileUploads } from './files'
import { cleanPastedHTML, isStructuredHTML, looksLikeMarkdown, MarkdownPaste, pastesPending, setPasteMarkdown, type PasteMarkdown } from './paste'
import { subscribeAnnouncer } from '../ui/announce'
import { schemaExtensions } from './schema'
import type { Doc } from './schema/model'

const P1 = '# T\n\n- a\n- b\n\n```go\nx\n```\n\n| a | b |\n|---|---|\n| 1 | 2 |\n\n[x](https://e.com)'
const P4 =
  '<h2 style="color:red" class="x">T</h2><p><span style="font-family:Comic">a <b>b</b> <a href="javascript:alert(1)">bad</a> <a href="https://e.com">ok</a></span></p><ul><li>i</li></ul><script>window.__pwned=1</script><img src="x" onerror="window.__pwned=1">'

describe('looksLikeMarkdown', () => {
  it('finds Markdown lines and links', () => {
    for (const md of [P1, '## Notes', '- item', '* item', '1. one', '- [ ] task', '```', '~~~mermaid', '> quote', '| a | b |\n| --- | :-: |', 'see [docs](https://e.com/x) here']) {
      expect(looksLikeMarkdown(md), md).toBe(true)
    }
  })
  it('leaves plain text alone', () => {
    for (const text of ['hello\nworld', 'https://e.com/x.png', 'a - b', '#hashtag', 'costs $5 [approx]', '---']) {
      expect(looksLikeMarkdown(text), text).toBe(false)
    }
  })
})

describe('isStructuredHTML', () => {
  it('sees structure the schema keeps', () => {
    expect(isStructuredHTML(P4)).toBe(true)
    expect(isStructuredHTML('<p>a <em>b</em></p>')).toBe(true)
    expect(isStructuredHTML('<b style="font-weight:normal;" id="docs-internal-guid-1"><h1>T</h1></b>')).toBe(true)
  })
  it('ignores styled text only (VS Code) and the Google Docs wrapper', () => {
    expect(isStructuredHTML('<div style="color:#ccc"><div><span style="color:#569cd6">#</span><span> T</span></div><br><div><span>- a</span></div></div>')).toBe(false)
    expect(isStructuredHTML('<b style="font-weight:normal;" id="docs-internal-guid-1"><span>plain</span></b>')).toBe(false)
    expect(isStructuredHTML('')).toBe(false)
  })
})

describe('cleanPastedHTML', () => {
  it('drops scripts, styling, classes, handlers and comments', () => {
    const out = cleanPastedHTML(P4 + '<!-- c --><style>p{}</style><iframe src="https://e.com"></iframe><svg><script>1</script></svg>')
    expect(out).not.toMatch(/<script|<style|style=|class=|onerror|font-family|iframe|svg|<!--/)
    expect(out).toContain('<h2>T</h2>')
    expect(out).toContain('<a href="https://e.com">ok</a>')
  })
  it('keeps bold, italic and strike styles as elements, and code languages', () => {
    const out = cleanPastedHTML(
      '<span style="font-weight:700; color:red">b</span><span style="font-style:italic;background:url(x)">i</span><span style="text-decoration: line-through">s</span><pre><code class="hljs language-go">x</code></pre>',
    )
    expect(out).toContain('<span><strong>b</strong></span>')
    expect(out).toContain('<span><em>i</em></span>')
    expect(out).toContain('<span><s>s</s></span>')
    expect(out).toContain('<code class="language-go">x</code>')
    expect(out).not.toMatch(/style/)
  })
  it('unwraps a bold element styled not bold (the Google Docs wrapper)', () => {
    expect(cleanPastedHTML('<b style="font-weight:normal;" id="docs-internal-guid-1"><p>a <b>b</b></p></b>')).toBe('<p>a <b>b</b></p>')
  })
  it('renames style attributes only inside tags, so text that mentions them stays', () => {
    expect(cleanPastedHTML('<p class="a"style="font-weight:bold">x style=y</p>')).toBe('<p><strong>x style=y</strong></p>')
  })
  it('cleans any ProseMirror copy, keeping the data-* attributes and code languages the schema reads', () => {
    const own = '<p data-pm-slice="1 1 []" data-id="x1" class="x" style="color:red">a<input type="checkbox"></p><pre><code class="hljs language-go">x</code></pre>'
    expect(cleanPastedHTML(own)).toBe('<p data-pm-slice="1 1 []" data-id="x1">a</p><pre><code class="language-go">x</code></pre>')
  })
  it('counts as bold only bold, bolder or 600 and over, and adds none where the tag is bold already', () => {
    for (const w of ['inherit', 'var(--w)', '400 !important', '500']) {
      expect(cleanPastedHTML(`<span style="font-weight:${w}">a</span>`), w).toBe('<span>a</span>')
    }
    for (const w of ['bold', 'bolder', '600', '700 !important']) {
      expect(cleanPastedHTML(`<span style="font-weight:${w}">a</span>`), w).toBe('<span><strong>a</strong></span>')
    }
    expect(cleanPastedHTML('<h1 style="font-weight:600">T</h1><table><tbody><tr><th style="font-weight:700">h</th></tr></tbody></table><b style="font-weight:bold">b</b>')).toBe(
      '<h1>T</h1><table><tbody><tr><th>h</th></tr></tbody></table><b>b</b>',
    )
  })
  it('keeps the word style in attribute values', () => {
    expect(cleanPastedHTML('<a href="https://e.com" title="the style guide" style="color:red">x</a><img src="https://e.com/a.png" alt="a style=b">')).toBe(
      '<a href="https://e.com" title="the style guide">x</a><img src="https://e.com/a.png" alt="a style=b">',
    )
  })
})

// ---- pasting into an editor ----------------------------------------------------------

beforeAll(() => {
  if (typeof globalThis.ClipboardEvent === 'undefined') {
    // jsdom has no ClipboardEvent; ProseMirror's pasteHTML and pasteText make one.
    globalThis.ClipboardEvent = class extends Event {
      clipboardData = null
    } as unknown as typeof ClipboardEvent
  }
})

let editor: Editor | undefined
afterEach(() => editor?.destroy())

function make(content = '<p></p>') {
  editor = new Editor({ element: document.createElement('div'), extensions: [...schemaExtensions(), FileUploads, MarkdownPaste], content })
  editor.view.dispatch(editor.state.tr.setSelection(TextSelection.atEnd(editor.state.doc)))
  return editor
}

/** Pastes through the editor's paste handlers, as a real paste event would. */
function paste(e: Editor, data: Record<string, string>): boolean {
  const event = {
    clipboardData: { getData: (t: string) => data[t] ?? '', files: [] as unknown as FileList, types: Object.keys(data) },
    preventDefault() {},
  } as unknown as ClipboardEvent
  let handled = false
  e.view.someProp('handlePaste', (f) => {
    handled = f(e.view, event, e.state.selection.content()) || handled
    return handled
  })
  return handled
}

const settle = () => new Promise((r) => setTimeout(r, 0))
const types = (e: Editor) => (e.getJSON().content ?? []).map((n) => n.type)

const tree: Doc = {
  schemaVersion: 1,
  content: [
    { type: 'heading', attrs: { id: '019a0000-0000-7000-8000-000000000001', level: 1 }, content: [{ type: 'text', text: 'T' }] },
    {
      type: 'bulletList',
      attrs: { id: '019a0000-0000-7000-8000-000000000002' },
      content: [{ type: 'listItem', attrs: { id: '019a0000-0000-7000-8000-000000000003' }, content: [{ type: 'paragraph', attrs: { id: '019a0000-0000-7000-8000-000000000004' }, content: [{ type: 'text', text: 'a' }] }] }],
    },
    { type: 'codeBlock', attrs: { id: '019a0000-0000-7000-8000-000000000005', language: 'go' }, content: [{ type: 'text', text: 'x' }] },
    {
      type: 'paragraph',
      attrs: { id: '019a0000-0000-7000-8000-000000000006' },
      content: [{ type: 'text', text: 'x', marks: [{ type: 'link', attrs: { href: 'https://e.com', title: '' } }] }],
    },
  ],
}

describe('Markdown paste', () => {
  it('inserts the converted blocks where the paste was made, with fresh ids', async () => {
    const e = make()
    const asked: string[] = []
    setPasteMarkdown(e, async (md) => {
      asked.push(md)
      return tree
    })
    expect(paste(e, { 'text/plain': P1 })).toBe(true)
    await settle()
    expect(asked).toEqual([P1])
    expect(types(e)).toEqual(['heading', 'bulletList', 'codeBlock', 'paragraph'])
    const json = e.getJSON().content ?? []
    expect(json[2].attrs?.language).toBe('go')
    expect(json[3].content?.[0].marks?.[0].attrs?.href).toBe('https://e.com')
    const ids = json.map((n) => n.attrs?.id as string)
    expect(new Set(ids).size).toBe(ids.length)
    expect(ids).not.toContain('019a0000-0000-7000-8000-000000000001')
  })

  it('counts pastes being converted, and says one that finished after the editor left edit mode was not added', async () => {
    const said: string[] = []
    const stop = subscribeAnnouncer((text) => said.push(text))
    try {
      const e = make()
      let done: (d: Doc) => void = () => {}
      setPasteMarkdown(e, () => new Promise<Doc>((resolve) => (done = resolve)))
      expect(paste(e, { 'text/plain': P1 })).toBe(true)
      expect(pastesPending(e.state)).toBe(1)
      e.setEditable(false, false)
      done(tree)
      await settle()
      expect(pastesPending(e.state)).toBe(0)
      expect(types(e)).not.toContain('heading')
      expect(said.some((t) => t.startsWith('The pasted text wasn’t added'))).toBe(true)
    } finally {
      stop()
    }
  })

  it('pastes the text as plain text when the conversion fails', async () => {
    const e = make()
    setPasteMarkdown(e, () => Promise.reject(new Error('offline')))
    expect(paste(e, { 'text/plain': '# T\n\n- a' })).toBe(true)
    await settle()
    expect(types(e)).not.toContain('heading')
    expect(e.state.doc.textContent).toContain('# T')
  })

  it('replaces the whole document when everything was selected', async () => {
    const e = make('<p>one</p><p>two</p>')
    setPasteMarkdown(e, async () => tree)
    e.commands.selectAll()
    expect(e.state.selection).toBeInstanceOf(AllSelection)
    expect(paste(e, { 'text/plain': P1 })).toBe(true)
    await settle()
    expect(types(e)).toEqual(['heading', 'bulletList', 'codeBlock', 'paragraph'])
    expect(e.state.doc.textContent).not.toMatch(/one|two/)
  })

  it('keeps the paste position while other edits land', async () => {
    const e = make('<p>one</p><p></p>')
    let resolve: (d: Doc) => void = () => {}
    setPasteMarkdown(e, () => new Promise<Doc>((r) => (resolve = r)))
    paste(e, { 'text/plain': '# T' })
    e.view.dispatch(e.state.tr.insertText('zero ', 1))
    resolve({ schemaVersion: 1, content: [tree.content[0]] })
    await settle()
    expect(types(e)).toEqual(['paragraph', 'heading'])
    expect(e.state.doc.firstChild?.textContent).toBe('zero one')
  })

  it('declines plain text, structured HTML, the editor’s own copies, code and hosts without conversion', () => {
    const convert: PasteMarkdown = async () => tree
    const e = make()
    setPasteMarkdown(e, convert)
    expect(paste(e, { 'text/plain': 'hello\nworld' })).toBe(false)
    expect(paste(e, { 'text/plain': '# T', 'text/html': '<h1>T</h1>' })).toBe(false)
    expect(paste(e, { 'text/plain': '# T', 'text/html': '<p data-pm-slice="0 0 []">T</p>' })).toBe(false)
    // VS Code: styled text only, so its Markdown text/plain is used.
    expect(paste(e, { 'text/plain': '# T', 'text/html': '<div style="color:red"><span># T</span></div>' })).toBe(true)
    const code = make('<pre><code>x</code></pre>')
    setPasteMarkdown(code, convert)
    code.view.dispatch(code.state.tr.setSelection(TextSelection.create(code.state.doc, 2)))
    expect(paste(code, { 'text/plain': '# T' })).toBe(false)
    const none = make()
    expect(paste(none, { 'text/plain': '# T' })).toBe(false)
  })
})

describe('web HTML paste', () => {
  it('keeps blocks and marks, drops styling, unsafe links and scripts', async () => {
    const e = make()
    e.view.pasteHTML(P4)
    await settle()
    expect((globalThis as { __pwned?: number }).__pwned).toBeUndefined()
    const json = e.getJSON().content ?? []
    expect(json.map((n) => n.type)).toEqual(['heading', 'paragraph', 'bulletList'])
    expect(json[0].attrs?.level).toBe(2)
    const marks = (json[1].content ?? []).flatMap((t) => (t.marks ?? []).map((m) => `${m.type}:${(m.attrs?.href as string | undefined) ?? ''}`))
    expect(marks).toEqual(['bold:', 'link:https://e.com'])
    expect(e.getHTML()).not.toMatch(/style=|class=|javascript:/)
  })
})
