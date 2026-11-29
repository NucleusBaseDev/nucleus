import { describe, expect, it } from 'vitest'
import { createElement } from 'react'
import { render, screen } from '@testing-library/react'
import { Diff } from './VersionPreview'
import { formattingChanges, describeStructure, diffLines } from './versionDiff'
import type { DocNode } from '../../editor/schema/model'

describe('history differences', () => {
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
