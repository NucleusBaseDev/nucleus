import type { Doc, DocNode } from '../src/editor/schema/model.ts'

// A sample of every block, inline and mark type (the story 4 proof page's seed).
// Ids are omitted; openEditor assigns them before creating the page.

const t = (text: string, ...marks: string[]): DocNode =>
  marks.length ? { type: 'text', text, marks: marks.map((m) => ({ type: m })) } : { type: 'text', text }
const p = (...content: DocNode[]): DocNode => (content.length ? { type: 'paragraph', content } : { type: 'paragraph' })
const h = (level: number, text: string): DocNode => ({ type: 'heading', attrs: { level }, content: [t(text)] })
const li = (...content: DocNode[]): DocNode => ({ type: 'listItem', content })
const task = (checked: boolean, text: string): DocNode => ({ type: 'taskItem', attrs: { checked }, content: [p(t(text))] })
const cell = (type: 'tableHeader' | 'tableCell', ...content: DocNode[]): DocNode => ({ type, ...(content.length ? { content } : {}) })
const row = (type: 'tableHeader' | 'tableCell', ...cells: string[]): DocNode => ({
  type: 'tableRow',
  content: cells.map((c) => cell(type, ...(c ? [t(c)] : []))),
})

export const SAMPLE_DOC: Doc = {
  schemaVersion: 1,
  content: [
    h(1, 'Welcome to the editor'),
    p(
      t('Everything on this page is one continuous editor. Type '),
      t('/', 'code'),
      t(' for blocks, select text for '),
      t('bold', 'bold'),
      t(', '),
      t('italic', 'italic'),
      t(', '),
      t('code', 'code'),
      t(', '),
      t('highlight', 'highlight'),
      t(' and '),
      { type: 'text', text: 'links', marks: [{ type: 'link', attrs: { href: 'https://example.com/nucleus', title: '' } }] },
      t('. Changes stay in this browser.'),
    ),
    p(t('Struck text', 'strike'), t(' and a line'), { type: 'hardBreak' }, t('break.')),
    h(2, 'Lists'),
    { type: 'bulletList', content: [li(p(t('A bullet'))), li(p(t('With a nested list')), { type: 'bulletList', content: [li(p(t('Nested')))] })] },
    { type: 'orderedList', attrs: { start: 1 }, content: [li(p(t('First'))), li(p(t('Second')))] },
    { type: 'taskList', content: [task(true, 'A done task'), task(false, 'An open task')] },
    h(3, 'Quote and divider'),
    { type: 'blockquote', content: [p(t('A quote holds any blocks.'))] },
    { type: 'horizontalRule' },
    h(2, 'Code'),
    {
      type: 'codeBlock',
      attrs: { language: 'typescript' },
      content: [t('export function greet(name: string): string {\n\t// tabs and  spaces stay exact\n  return `Hello, ${name}` + 42\n}')],
    },
    h(2, 'Table'),
    {
      type: 'table',
      content: [row('tableHeader', 'Event', 'Payload', 'Who listens'), row('tableCell', 'issue.updated', 'id, revision', 'Board, Today'), row('tableCell', 'page.updated', 'id', 'Editor')],
    },
    h(2, 'Callouts and toggles'),
    { type: 'callout', attrs: { type: 'NOTE' }, content: [p(t('Keep it quiet.', 'bold'), t(' A callout is a GitHub alert in Markdown.'))] },
    { type: 'callout', attrs: { type: 'WARNING' }, content: [p(t('Warnings use the same calm style.'))] },
    {
      type: 'toggle',
      content: [{ type: 'toggleSummary', content: [t('A toggle: click the chevron')] }, p(t('Hidden until opened.'))],
    },
    h(2, 'References and media'),
    p(
      t('Links to a page '),
      { type: 'pageLink', attrs: { pageId: '019a0000-0000-7000-8000-0000000000a1', text: 'Architecture' } },
      t(', a section '),
      {
        type: 'sectionLink',
        attrs: { pageId: '019a0000-0000-7000-8000-0000000000a1', blockId: '019a0000-0000-7000-8000-0000000000b2', text: 'Reconnect' },
      },
      t(' and an issue '),
      { type: 'issueRef', attrs: { issueId: '019a0000-0000-7000-8000-000000000007', text: 'BLD-31' } },
      t('.'),
    ),
    { type: 'image', attrs: { src: 'nucleus://file/019a0000-0000-7000-8000-0000000000f1', alt: 'Live updates diagram', title: 'Uploaded images show here' } },
    { type: 'attachment', attrs: { fileId: '019a0000-0000-7000-8000-0000000000f2' } },
    { type: 'videoEmbed', attrs: { url: 'https://www.youtube.com/watch?v=dQw4w9WgXcQ' } },
    p(),
  ],
}

/** A page that asks to choose: one of a few, any of many (one with options of its own), and a list to do. */
export const CHOICES_DOC: Doc = {
  schemaVersion: 1,
  content: [
    p(t('Look at the drawings, then choose one base and everything that should change.')),
    h(3, 'Choose the base'),
    { type: 'taskList', attrs: { choice: 'one' }, content: [task(true, 'Keep the page as it is, with the outline beside it'), task(false, 'Outline in a menu only'), task(false, 'Outline above the text')] },
    h(3, 'Choose what changes'),
    {
      type: 'taskList',
      attrs: { choice: 'any' },
      content: [
        task(true, 'Lines stop at 75 characters'),
        { type: 'taskItem', attrs: { checked: true }, content: [p(t('Wide blocks use all the room')), { type: 'taskList', attrs: { choice: 'any' }, content: [task(true, 'Tables'), task(false, 'Diagrams')] }] },
        task(false, 'Larger text on the phone'),
      ],
    },
    h(3, 'Then do'),
    { type: 'taskList', content: [task(true, 'Draw the page'), task(false, 'Tell the others')] },
  ],
}
