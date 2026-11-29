import { afterEach, describe, expect, it } from 'vitest'
import { createElement } from 'react'
import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { Diff } from './UnifiedDiff'
import { collapseUnchanged, formattingChanges, describeStructure, diffLines, unifiedDiff } from './versionDiff'
import type { Doc, DocNode } from '../../editor/schema/model'

describe('history differences', () => {
  afterEach(cleanup)
  it('preserves unchanged lines in a large comparison', () => {
    const a = Array.from({ length: 2500 }, (_, i) => `line ${i}`)
    const b = [...a]; b[100] = 'changed early'; b[2300] = 'changed late'
    expect(diffLines(a, b)).toEqual([
      { kind: 'removed', text: 'line 100' }, { kind: 'added', text: 'changed early' },
      { kind: 'removed', text: 'line 2300' }, { kind: 'added', text: 'changed late' },
    ])
  })
  it('tracks the affected spans when marks move or are removed', () => {
    const bold = (text: string): DocNode => ({ type: 'text', text, marks: [{ type: 'bold' }] })
    const plain = (text: string): DocNode => ({ type: 'text', text })
    const before = [bold('one'), plain(' '), bold('two')]
    expect(formattingChanges(before, [plain('one '), bold('two')])).toEqual([{ text: 'one', before: 'bold', after: '' }])
    expect(formattingChanges([bold('one'), plain(' two')], [plain('one '), bold('two')])).toEqual([
      { text: 'one', before: 'bold', after: '' }, { text: 'two', before: '', after: 'bold' },
    ])
    const link = (text: string): DocNode => ({ type: 'text', text, marks: [{ type: 'link', attrs: { href: '/a' } }] })
    expect(formattingChanges([link('one'), plain(' two')], [plain('one '), link('two')])).toEqual([
      { text: 'one', before: 'link {"href":"/a"}', after: '' }, { text: 'two', before: '', after: 'link {"href":"/a"}' },
    ])
  })
  it('presents which text gained or lost a mark', () => {
    const node = (text: string, bold: boolean): DocNode => ({ type: 'text', text, ...(bold ? { marks: [{ type: 'bold' }] } : {}) })
    render(createElement(Diff, { beforeName: 'name', afterName: 'name', beforeAttrs: {}, afterAttrs: {}, before: { schemaVersion: 1, content: [{ type: 'paragraph', content: [node('one', true), node(' two', false)] }] }, after: { schemaVersion: 1, content: [{ type: 'paragraph', content: [node('one ', false), node('two', true)] }] } }))
    expect(screen.getByText(/Formatting on “one”/)).toBeTruthy()
    expect(screen.getByText(/Formatting on “two”/)).toBeTruthy()
  })
  it('does not treat edits to bold text as formatting changes', () => {
    const bold = (text: string): DocNode[] => [{ type: 'text', text, marks: [{ type: 'bold' }] }]
    expect(formattingChanges(bold('before'), bold('after'))).toEqual([])
    expect(formattingChanges(bold('short'), bold('shorter'))).toEqual([])
  })
  it('detects link attributes and structural changes', () => {
    const doc = (text: string, href: string, type = 'paragraph'): DocNode[] => [{ type, content: [{ type: 'text', text, marks: [{ type: 'bold' }, { type: 'link', attrs: { href } }] }] }]
    expect(formattingChanges(doc('same', '/a'), doc('same', '/b'))).toEqual([{ text: 'same', before: 'bold; link {"href":"/a"}', after: 'bold; link {"href":"/b"}' }])
    expect(describeStructure(doc('before', '/a'))).not.toBe(describeStructure(doc('after', '/b', 'heading')))
  })
  it('reports structure and link target changes alongside text changes', () => {
    const text = (value: string, href: string): DocNode => ({ type: 'text', text: value, marks: [{ type: 'link', attrs: { href } }] })
    render(createElement(Diff, { beforeName: 'name', afterName: 'name', beforeAttrs: {}, afterAttrs: {}, before: { schemaVersion: 1, content: [{ type: 'paragraph', content: [text('old', '/old')] }] }, after: { schemaVersion: 1, content: [{ type: 'heading', attrs: { level: 2 }, content: [text('new', '/new')] }] } }))
    expect(screen.getByText('Document structure changed.')).toBeTruthy()
    expect(screen.getByText(/\/old/)).toBeTruthy()
    expect(screen.getByText(/\/new/)).toBeTruthy()
    expect(screen.getByText('old').tagName).toBe('DEL')
    expect(screen.getByText('new').tagName).toBe('INS')
  })

})

describe('the unified diff', () => {
  afterEach(cleanup)
  const lines = (n: number, from = 0) => Array.from({ length: n }, (_, i) => `line ${from + i}`)
  const text = (...values: string[]): Doc => ({ schemaVersion: 1, content: values.map((value) => ({ type: 'paragraph', content: [{ type: 'text', text: value }] })) })
  const base = { beforeName: 'name', afterName: 'name', beforeAttrs: {}, afterAttrs: {}, before: text('same'), after: text('same') }

  it('keeps every line in one column, removed before added in each change', () => {
    expect(unifiedDiff(['a', 'b', 'c', 'd'], ['a', 'x', 'y', 'd'])).toEqual([
      { kind: 'same', text: 'a' },
      { kind: 'removed', text: 'b' },
      { kind: 'removed', text: 'c' },
      { kind: 'added', text: 'x' },
      { kind: 'added', text: 'y' },
      { kind: 'same', text: 'd' },
    ])
  })

  it('keeps unchanged lines of a large comparison in place', () => {
    const a = lines(2500)
    const b = [...a]
    b[100] = 'changed early'
    b[2300] = 'changed late'
    const rows = unifiedDiff(a, b)
    expect(rows).toHaveLength(2502)
    expect(rows.filter((r) => r.kind !== 'added').map((r) => r.text)).toEqual(a)
    expect(rows.filter((r) => r.kind !== 'removed').map((r) => r.text)).toEqual(b)
  })

  it('shows three lines of context and collapses the other unchanged runs', () => {
    const a = lines(20)
    const b = [...a]
    b[10] = 'changed'
    const runs = collapseUnchanged(unifiedDiff(a, b))
    expect(runs.map((r) => [r.collapsed, r.rows.length])).toEqual([
      [true, 7],
      [false, 8],
      [true, 6],
    ])
    expect(runs[1].rows.map((r) => r.text)).toEqual([...lines(3, 7), 'line 10', 'changed', ...lines(3, 11)])
  })

  it('expands a collapsed run and moves focus to its first line', () => {
    const a = lines(12)
    const { container } = render(createElement(Diff, { ...base, before: text(...a), after: text(...a, 'new') }))
    expect(screen.queryByText('line 0')).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: 'Show 9 unchanged lines' }))
    expect(screen.getByText('line 0')).toBeTruthy()
    expect(document.activeElement?.textContent).toBe('line 0')
    expect(screen.queryByRole('button', { name: /unchanged/ })).toBeNull()
    const added = container.querySelector('.diff-line[data-kind="added"]')!
    expect(added.querySelector('.diff-mark')?.textContent).toBe('+')
    expect(added.querySelector('.sr-only')?.textContent).toBe('Added: ')
    expect(added.querySelector('ins')?.textContent).toBe('new')
  })

  it('marks the older side − and the newer +, each with a spoken word', () => {
    const { container } = render(createElement(Diff, { ...base, before: text('old words'), after: text('new words') }))
    const rows = [...container.querySelectorAll('.diff-line')]
    expect(rows.map((r) => [r.querySelector('.diff-mark')?.textContent, r.querySelector('.sr-only')?.textContent, r.querySelector('del, ins')?.textContent])).toEqual([
      ['−', 'Removed: ', 'old words'],
      ['+', 'Added: ', 'new words'],
    ])
  })

  it('names changed status, folder and title, and never shows an id', () => {
    const names = {
      status: (id: string) => ({ 's-1': 'Todo', 's-2': 'Done' })[id],
      folder: (id: string) => ({ 'f-1': 'Specs' })[id],
    }
    const { container } = render(
      createElement(Diff, {
        ...base,
        names,
        nameLabel: 'Title',
        beforeName: 'Old title',
        afterName: 'New title',
        beforeAttrs: { title: 'Old title', statusId: 's-1', folderId: 'f-gone' },
        afterAttrs: { title: 'New title', statusId: 's-2', folderId: 'f-1' },
      }),
    )
    const fields = [...container.querySelectorAll('.diff-field')].map((f) => [f.querySelector('.diff-field-label')?.textContent, f.querySelector('del')?.textContent, f.querySelector('ins')?.textContent])
    expect(fields).toEqual([
      ['Title', 'Old title', 'New title'],
      ['Status', 'Todo', 'Done'],
      ['Folder', 'Unknown folder', 'Specs'],
    ])
    expect(container.textContent).not.toMatch(/s-1|s-2|f-1|f-gone/)
    expect(screen.queryByText('No differences.')).toBeNull()
  })

  it('says Unknown status for one that no longer exists', () => {
    const { container } = render(createElement(Diff, { ...base, beforeAttrs: { statusId: 's-deleted' }, afterAttrs: { statusId: 's-other' } }))
    expect(container.querySelector('del')?.textContent).toBe('Unknown status')
    expect(container.textContent).not.toContain('s-deleted')
  })

  it('says only "No differences." for an equal pair', () => {
    const attrs = { title: 'name', statusId: 's-1' }
    const { container } = render(createElement(Diff, { ...base, beforeAttrs: attrs, afterAttrs: { ...attrs } }))
    expect(screen.getByText('No differences.')).toBeTruthy()
    expect(container.querySelector('.diff-lines')).toBeNull()
    expect(container.querySelector('del, ins')).toBeNull()
  })
})
