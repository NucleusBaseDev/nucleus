import { cleanup, render, screen, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { Doc, DocNode } from '../../editor/schema/model'
import type { DiffMark } from '../../editor/diffMarks'
import { countChanges, diffDocs } from './docDiff'
import { PageDiff } from './PageDiff'

// The editor the diff view renders watches its size; jsdom has no ResizeObserver.
beforeEach(() => {
  vi.stubGlobal(
    'ResizeObserver',
    class {
      observe() {}
      unobserve() {}
      disconnect() {}
    },
  )
})
afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

let n = 0
const id = (name?: string) => name ?? `0198c9a0-0000-7000-8000-${String(++n).padStart(12, '0')}`
const FIXED = '0198c9a0-0000-7000-8000-0000000000f1'
const text = (t: string, ...marks: string[]): DocNode => ({ type: 'text', text: t, ...(marks.length ? { marks: marks.map((type) => ({ type })) } : {}) })
const para = (content: string | DocNode[], blockId = id()): DocNode => ({ type: 'paragraph', attrs: { id: blockId }, content: typeof content === 'string' ? [text(content)] : content })
const doc = (...content: DocNode[]): Doc => ({ schemaVersion: 1, content })
const task = (t: string, checked: boolean, itemId: string, textId: string): DocNode => ({
  type: 'taskList',
  attrs: { id: FIXED },
  content: [{ type: 'taskItem', attrs: { id: itemId, checked }, content: [para(t, textId)] }],
})

/** The text a mark covers in the merged tree. */
function covered(content: DocNode[], mark: DiffMark): string {
  let node: DocNode = { type: 'doc', content }
  for (const i of mark.path) node = node.content![i]
  const flat = (x: DocNode): string => x.text ?? (x.content ?? []).map(flat).join('')
  return 'from' in mark && mark.from !== undefined ? flat(node).slice(mark.from, mark.to) : flat(node)
}
const summary = (older: Doc, newer: Doc) => {
  const d = diffDocs(older, newer)
  return d.marks.map((m) => [m.kind, covered(d.content, m), ...('note' in m ? [m.note] : [])])
}

describe('diffDocs', () => {
  it('compares HTML as text and never runs a preview in the diff', () => {
    const blockId = id()
    const html = (source: string): DocNode => ({ type: 'htmlBlock', attrs: { id: blockId }, content: [text(source)] })
    const older = doc(html('<script>old()</script>'))
    const newer = doc(html('<script>new()</script>'))
    expect(summary(older, newer)).toEqual([['removed', 'old'], ['added', 'new']])
    render(<PageDiff kind="page" older={{ label: 'old', name: 'Title', attributes: {}, tree: older }} newer={{ label: 'new', name: 'Title', attributes: {}, tree: newer }} />)
    expect(screen.getByTestId('editor-diff').textContent).toContain('<script>')
    expect(screen.queryByRole('button', { name: 'Run preview' })).toBeNull()
    expect(document.querySelector('iframe')).toBeNull()
  })

  it('marks a replaced word in place, keeping the rest', () => {
    const p = id()
    const d = diffDocs(doc(para('the old layout stays', p)), doc(para('the new layout stays', p)))
    expect(d.content).toHaveLength(1)
    expect(d.content[0].content![0].text).toBe('the oldnew layout stays')
    expect(summary(doc(para('the old layout stays', p)), doc(para('the new layout stays', p)))).toEqual([
      ['removed', 'old'],
      ['added', 'new'],
    ])
  })

  it('reads a rewritten phrase as one removal and one addition', () => {
    const p = id()
    expect(summary(doc(para('keep one two end', p)), doc(para('keep three four end', p)))).toEqual([
      ['removed', 'one two'],
      ['added', 'three four'],
    ])
  })

  it('names formatting changes on the text they cover', () => {
    const p = id()
    expect(summary(doc(para([text('a plain word')], p)), doc(para([text('a '), text('plain', 'bold'), text(' word')], p)))).toEqual([['formatted', 'plain', 'Made bold']])
    expect(summary(doc(para([text('gone', 'italic', 'bold')], p)), doc(para('gone', p)))).toEqual([['formatted', 'gone', 'Bold removed, italic removed']])
  })

  it('marks whole blocks added and removed', () => {
    const [a, b] = [id(), id()]
    expect(summary(doc(para('stays', a), para('goes away', b)), doc(para('stays', a)))).toEqual([['removed', 'goes away']])
    expect(summary(doc(para('stays', a)), doc(para('arrives', b), para('stays', a)))).toEqual([['added', 'arrives']])
  })

  it('shows nothing when only the block ids were rewritten', () => {
    expect(diffDocs(doc(para('same words'), para('more words')), doc(para('same words'), para('more words'))).marks).toEqual([])
  })

  it('compares a rewritten block with a new id in place', () => {
    expect(summary(doc(para('shared words then old')), doc(para('shared words then new')))).toEqual([
      ['removed', 'old'],
      ['added', 'new'],
    ])
  })

  it('names a ticked task and a changed heading level', () => {
    const [item, p, h] = [id(), id(), id()]
    expect(summary(doc(task('Do it', false, item, p)), doc(task('Do it', true, item, p)))).toEqual([['changed', 'Do it', 'Ticked']])
    const heading = (level: number): DocNode => ({ type: 'heading', attrs: { id: h, level }, content: [text('Title')] })
    expect(summary(doc(heading(2)), doc(heading(3)))).toEqual([['changed', 'Title', 'Heading level 2 to 3']])
    const choice = { ...task('Do it', false, item, p), attrs: { id: FIXED, choice: 'one' } }
    expect(summary(doc(task('Do it', false, item, p)), doc(choice)).map(([, , note]) => note)).toEqual(['Kind of checklist changed'])
  })

  it('shows a changed link chip as one out, one in', () => {
    const p = id()
    const chip = (pageId: string): DocNode => ({ type: 'pageLink', attrs: { pageId, text: 'Page' } })
    const d = diffDocs(doc(para([text('see '), chip('0198c9a0-0000-7000-8000-0000000000a1')], p)), doc(para([text('see '), chip('0198c9a0-0000-7000-8000-0000000000a2')], p)))
    expect(d.marks.map((m) => m.kind)).toEqual(['removed', 'added'])
    expect(d.content[0].content!.filter((x) => x.type === 'pageLink')).toHaveLength(2)
  })

  it('shows named link chips, named attachments and the ticked task in the merged view', async () => {
    const [p, item, taskText, attachment, oldPage, newPage, oldSection, newSection, oldIssue, newIssue, oldFile, newFile] = Array.from({ length: 12 }, () => id())
    const tree = (after: boolean) => doc(
      para([
        { type: 'pageLink', attrs: { pageId: after ? newPage : oldPage, text: after ? 'New page' : 'Old page' } },
        text(' and '),
        { type: 'sectionLink', attrs: { pageId: newPage, blockId: after ? newSection : oldSection, text: after ? 'New section' : 'Old section' } },
        text(' and '),
        { type: 'issueRef', attrs: { issueId: after ? newIssue : oldIssue, text: after ? 'NEW-1' : 'OLD-1' } },
      ], p),
      task('Do it', after, item, taskText),
      { type: 'attachment', attrs: { id: attachment, fileId: after ? newFile : oldFile } },
    )
    const files = {
      url: (fileId: string) => '/files/' + fileId,
      useFile: (fileId: string) => ({ name: fileId === oldFile ? 'old.txt' : 'new.txt', size: '1 B', type: 'TXT' }),
      upload: vi.fn(),
      limit: undefined,
    }
    render(<PageDiff kind="page" older={{ label: 'old', name: 'Title', attributes: {}, tree: tree(false) }} newer={{ label: 'new', name: 'Title', attributes: {}, tree: tree(true) }} files={files} />)
    const body = screen.getByTestId('editor-diff')
    await waitFor(() => {
      for (const label of ['Old page', 'Old section', 'OLD-1']) {
        expect([...body.querySelectorAll('del')].some((el) => el.textContent?.includes(label))).toBe(true)
      }
      for (const label of ['New page', 'New section', 'NEW-1']) {
        expect([...body.querySelectorAll('ins')].some((el) => el.textContent?.includes(label))).toBe(true)
      }
      expect(body.querySelector('[data-diff-block="removed"] [data-testid="attachment-name"]')?.textContent).toBe('old.txt')
      expect(body.querySelector('[data-diff-block="added"] [data-testid="attachment-name"]')?.textContent).toBe('new.txt')
    })
    expect(body.querySelector('li[data-checked="true"]')).not.toBeNull()
    expect(diffDocs(tree(false), tree(true)).marks).toContainEqual({ kind: 'changed', path: [1, 0], note: 'Ticked' })
  })

  it('keeps one summary in a toggle and counts its body from after it', () => {
    const [t, s, p, q] = [id(), id(), id(), id()]
    const toggle = (title: string, summaryId: string, ...body: DocNode[]): DocNode => ({
      type: 'toggle',
      attrs: { id: t },
      content: [{ type: 'toggleSummary', attrs: { id: summaryId }, content: [text(title)] }, ...body],
    })
    const d = diffDocs(doc(toggle('Before', s, para('one', p))), doc(toggle('After', id(), para('one', p), para('two', q))))
    expect(d.content[0].content!.filter((x) => x.type === 'toggleSummary')).toHaveLength(1)
    expect(d.marks.map((m) => covered(d.content, m))).toEqual(['Before', 'After', 'two'])
  })

  it('marks changed text inside a toggle where it is', () => {
    const [t, s, p] = [id(), id(), id()]
    const toggle = (body: string): DocNode => ({ type: 'toggle', attrs: { id: t }, content: [{ type: 'toggleSummary', attrs: { id: s }, content: [text('Details')] }, para(body, p)] })
    expect(summary(doc(toggle('old words')), doc(toggle('new words')))).toEqual([
      ['removed', 'old'],
      ['added', 'new'],
    ])
  })

  it('marks an added table row as one block, and a changed image as one out, one in', () => {
    const cell = (cellId: string, t: string): DocNode => ({ type: 'tableCell', attrs: { id: cellId }, content: [text(t)] })
    const row = (rowId: string, t: string, cellId: string): DocNode => ({ type: 'tableRow', attrs: { id: rowId }, content: [cell(cellId, t)] })
    const [table, r1, c1, r2, c2, image] = [id(), id(), id(), id(), id(), id()]
    const grid = (...rows: DocNode[]): DocNode => ({ type: 'table', attrs: { id: table }, content: rows })
    const picture = (alt: string): DocNode => ({ type: 'image', attrs: { id: image, src: 'https://example.test/a.png', alt } })
    const d = diffDocs(doc(grid(row(r1, 'one', c1)), picture('before')), doc(grid(row(r1, 'one', c1), row(r2, 'two', c2)), picture('after')))
    expect(d.marks).toEqual([
      { kind: 'added', path: [0, 1] },
      { kind: 'removed', path: [1] },
      { kind: 'added', path: [2] },
    ])
  })

  it('pairs a rewritten block whose word a mark splits', () => {
    const d = diffDocs(doc(para('internationalisation matters')), doc(para([text('inter'), text('national', 'bold'), text('isation counts')])))
    expect(d.content).toHaveLength(1)
  })

  it('reports a retargeted link and a section link moved to another block', () => {
    const p = id()
    const link = (href: string): DocNode => para([{ type: 'text', text: 'docs', marks: [{ type: 'link', attrs: { href } }] }], p)
    expect(summary(doc(link('https://a.example.test')), doc(link('https://b.example.test')))).toEqual([
      ['formatted', 'docs', 'Link changed from https://a.example.test to https://b.example.test'],
    ])
    const section = (blockId: string): DocNode => para([{ type: 'sectionLink', attrs: { pageId: '0198c9a0-0000-7000-8000-0000000000a1', blockId, text: 'Part' } }], p)
    expect(diffDocs(doc(section('0198c9a0-0000-7000-8000-0000000000b1')), doc(section('0198c9a0-0000-7000-8000-0000000000b2'))).marks.map((m) => m.kind)).toEqual(['removed', 'added'])
  })

  it('names what changed about a block: untick, code language, callout type, numbering', () => {
    const [list, item, p, code, callout, ordered, li, lp] = [id(), id(), id(), id(), id(), id(), id(), id()]
    const tree = (after: boolean) =>
      doc(
        { type: 'taskList', attrs: { id: list }, content: [{ type: 'taskItem', attrs: { id: item, checked: !after }, content: [para('Done once', p)] }] },
        { type: 'codeBlock', attrs: { id: code, language: after ? 'go' : 'sql' }, content: [text('x')] },
        { type: 'callout', attrs: { id: callout, type: after ? 'WARNING' : 'NOTE' }, content: [para('Careful', '0198c9a0-0000-7000-8000-0000000000c1')] },
        { type: 'orderedList', attrs: { id: ordered, start: after ? 3 : 1 }, content: [{ type: 'listItem', attrs: { id: li }, content: [para('Step', lp)] }] },
      )
    expect(diffDocs(tree(false), tree(true)).marks.map((m) => 'note' in m && m.note)).toEqual(['Unticked', 'Code language changed', 'Callout type changed', 'Numbering changed'])
  })

  const cell = (type: string, t: string, cellId = id()): DocNode => ({ type, attrs: { id: cellId }, content: [text(t)] })
  const row = (cells: DocNode[], rowId = id()): DocNode => ({ type: 'tableRow', attrs: { id: rowId }, content: cells })
  const grid = (tableId: string, ...rows: DocNode[]): DocNode => ({ type: 'table', attrs: { id: tableId }, content: rows })
  const widths = (content: DocNode[]) => content.map((table) => table.content!.map((r) => r.content!.length))

  it('keeps a rewritten cell in its column, whatever its new id says', () => {
    const [table, header] = [id(), row([cell('tableHeader', 'Name'), cell('tableHeader', 'Ready')])]
    const body = (ready: string) => row([cell('tableCell', 'Import'), cell('tableCell', ready)])
    const d = diffDocs(doc(grid(table, header, body('Yes'))), doc(grid(table, header, body('No'))))
    expect(widths(d.content)).toEqual([[2, 2]])
    expect(d.marks.map((m) => covered(d.content, m))).toEqual(['Yes', 'No'])
  })

  it('keeps the columns when a new header row pushes the old one into the body', () => {
    const [table, a, b] = [id(), id(), id()]
    const old = row([cell('tableHeader', 'Name', a), cell('tableHeader', 'Owner', b)], '0198c9a0-0000-7000-8000-0000000000d1')
    const d = diffDocs(
      doc(grid(table, old)),
      doc(grid(table, row([cell('tableHeader', 'Team'), cell('tableHeader', 'Lead')]), row([cell('tableCell', 'Name', a), cell('tableCell', 'Owner', b)], '0198c9a0-0000-7000-8000-0000000000d1'))),
    )
    expect(widths(d.content)).toEqual([[2, 2]])
  })

  it('shows a table old then new when its rows would come out of unequal width', () => {
    const [table, h1, h2, a1, a2, r1, r2] = [id(), id(), id(), id(), id(), id(), id()]
    const d = diffDocs(
      doc(grid(table, row([cell('tableHeader', 'A', h1), cell('tableHeader', 'B', h2)], r1), row([cell('tableCell', '1', a1), cell('tableCell', '2', a2)], r2))),
      doc(grid(table, row([cell('tableHeader', 'A', h1)], r1), row([cell('tableCell', '1', a1)], r2), row([cell('tableCell', '3')]))),
    )
    expect(d.marks).toEqual([
      { kind: 'removed', path: [0] },
      { kind: 'added', path: [1] },
    ])
    expect(widths(d.content)).toEqual([
      [2, 2],
      [1, 1, 1],
    ])
  })

  it('marks two edits far apart in a very long block, and nothing else', () => {
    const p = id()
    const lines = Array.from({ length: 400 }, (_, i) => `call_${i}(value_${i});`)
    const after = lines.map((l, i) => (i === 1 || i === 398 ? l.replace(`value_${i}`, 'changed') : l))
    const code = (all: string[]): DocNode => ({ type: 'codeBlock', attrs: { id: p }, content: [text(all.join('\n'))] })
    const d = diffDocs(doc(code(lines)), doc(code(after)))
    expect(d.marks.map((m) => covered(d.content, m))).toEqual(['value_1', 'changed', 'value_398', 'changed'])
    expect(d.content[0].content![0].text!.endsWith('call_399(value_399);')).toBe(true)
  })

  it('marks two edits in a very long list whose ids were all rewritten, and nothing else', () => {
    const lines = Array.from({ length: 1200 }, (_, i) => `entry ${i} of the register`)
    const after = lines.map((l, i) => (i === 1 || i === 1198 ? `something else ${i}` : l))
    const d = diffDocs(doc(...lines.map((l) => para(l))), doc(...after.map((l) => para(l))))
    expect(d.content.length).toBeLessThanOrEqual(1202)
    expect(new Set(d.marks.map((m) => m.path[0])).size).toBeLessThanOrEqual(4)
    const flat = (n: DocNode): string => n.text ?? (n.content ?? []).map(flat).join('')
    expect(flat(d.content.at(-1)!)).toBe('entry 1199 of the register')
  })

  it('compares deeply nested lists without growing without bound', () => {
    const build = (leaf: string) => {
      let node = para(leaf)
      for (let depth = 0; depth < 20; depth++) {
        node = { type: 'bulletList', attrs: { id: id() }, content: [{ type: 'listItem', attrs: { id: id() }, content: [para('level'), node] }] }
      }
      return doc(node)
    }
    expect(diffDocs(build('before'), build('after')).marks.map((m) => m.kind)).toEqual(['removed', 'added'])
  })

  it('compares by word where there are no spaces, and never splits an emoji', () => {
    const p = id()
    const d = diffDocs(doc(para('我们今天发布编辑器', p)), doc(para('我们明天发布编辑器', p)))
    expect(d.marks.map((m) => covered(d.content, m))).toEqual(['今天', '明天'])
    const e = diffDocs(doc(para('hi 👩‍💻 there', p)), doc(para('hi 👩‍🔬 there', p)))
    expect(e.marks.map((m) => covered(e.content, m))).toEqual(['👩‍💻', '👩‍🔬'])
  })

  it('reads an empty page and one blank line as the same', () => {
    expect(diffDocs(doc(), doc({ type: 'paragraph', attrs: { id: id() } })).marks).toEqual([])
  })

  it('compares an empty page', () => {
    expect(summary(doc(), doc(para('first')))).toEqual([['added', 'first']])
    expect(diffDocs(doc(), doc()).marks).toEqual([])
  })

  it('counts changes by kind', () => {
    expect(countChanges([{ kind: 'added' }, { kind: 'added' }, { kind: 'formatted' }])).toEqual({ added: 2, removed: 0, formatted: 1, changed: 0 })
  })
})

describe('PageDiff', () => {
  const side = (label: string, name: string, tree: Doc, attributes: Record<string, unknown>) => ({ label, name, tree, attributes })
  const names = {
    status: (s: string) => (s === 'todo' ? { name: 'Todo', category: 'unstarted' as const } : undefined),
  }

  it('shows the title, status chips by name and a count, never an id', () => {
    const tree = doc(para('body', FIXED))
    render(<PageDiff kind="issue" names={names} older={side('Version 1', 'Old name', tree, { title: 'Old name', statusId: 'todo' })} newer={side('Current', 'New name', tree, { title: 'New name', statusId: 'gone' })} />)
    expect(screen.getByTestId('diff-title').querySelector('del')!.textContent).toBe('Old')
    expect(screen.getByTestId('diff-title').querySelector('ins')!.textContent).toBe('New')
    const region = screen.getByRole('region', { name: 'Version differences' })
    expect(region.textContent).toContain('Todo')
    expect(region.textContent).toContain('Unknown status')
    expect(region.textContent).not.toContain('gone')
    expect(region.textContent).toContain('Changes from Version 1 to Current')
    expect(region.textContent).toContain('1 added')
    expect(region.textContent).toContain('1 removed')
    expect(region.textContent).toContain('1 changed')
  })

  it('shows type and priority chips by name, and skips them against a version that kept neither', () => {
    const tree = doc(para('body', FIXED))
    const typeNames = { ...names, type: (t: string) => ({ ty1: 'Task', ty2: 'Bug' })[t] }
    const { unmount } = render(
      <PageDiff kind="issue" names={typeNames} older={side('Version 1', 'N', tree, { title: 'N', statusId: 'todo', typeId: 'ty1', priority: 'none' })} newer={side('Current', 'N', tree, { title: 'N', statusId: 'todo', typeId: 'ty2', priority: 'urgent' })} />,
    )
    let region = screen.getByRole('region', { name: 'Version differences' })
    expect(region.textContent).toContain('TypeRemoved: Task→Added: Bug')
    expect(region.textContent).toContain('PriorityRemoved: No priority→Added: Urgent')
    expect(region.textContent).toContain('2 changed')
    expect(region.textContent).not.toContain('ty1')
    unmount()
    render(<PageDiff kind="issue" names={typeNames} older={side('Version 1', 'N', tree, { title: 'N', statusId: 'todo' })} newer={side('Current', 'N', tree, { title: 'N', statusId: 'todo', typeId: 'ty2', priority: 'urgent' })} />)
    region = screen.getByRole('region', { name: 'Version differences' })
    expect(region.textContent).toContain('No differences.')
  })

  it('redraws the page when the item as it is now moves on', () => {
    const before = side('Version 1', 'Name', doc(para('first words', FIXED)), { name: 'Name' })
    const { rerender } = render(<PageDiff kind="page" older={before} newer={side('Current', 'Name', before.tree, { name: 'Name' })} />)
    expect(screen.getByTestId('editor-diff').textContent).toBe('first words')
    rerender(<PageDiff kind="page" older={before} newer={side('Current', 'Name', doc(para('later words', FIXED)), { name: 'Name' })} />)
    const body = screen.getByTestId('editor-diff')
    expect(body.querySelector('del')!.textContent).toBe('first')
    expect(body.querySelector('ins')!.textContent).toBe('later')
    // Said as well as drawn, for screen readers.
    expect(body.textContent).toContain('(Removed) first')
    expect(body.textContent).toContain('(Added) later')
  })

  it('says when nothing differs, still showing the page', () => {
    const tree = doc(para('same body', FIXED))
    render(<PageDiff kind="page" older={side('Version 1', 'Name', tree, { name: 'Name' })} newer={side('Current', 'Name', tree, { name: 'Name' })} />)
    expect(screen.getByText('No differences.')).toBeTruthy()
    expect(screen.getByTestId('editor-diff').textContent).toContain('same body')
  })
})
