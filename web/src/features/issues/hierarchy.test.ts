import { describe, expect, it } from 'vitest'
import { descendantIds, mergeSubIssues, parentChoices, subIssuesOf } from './hierarchy'
import type { IssueRow } from '../../data/issues'

const row = (id: string, number: number, parentId = '', failed?: string) => ({ id, number, parentId, failed })

describe('sub-issues', () => {
  const rows = [row('a', 1), row('b', 4, 'a'), row('c', 2, 'a'), row('d', 3, 'c'), row('p', 0, 'a'), row('f', 5, 'a', 'refused'), row('x', 6)]

  it('lists direct sub-issues by number, unconfirmed last, refused left out', () => {
    expect(subIssuesOf(rows, 'a').map((r) => r.id)).toEqual(['c', 'b', 'p'])
    expect(subIssuesOf(rows, 'x')).toEqual([])
  })

  it('finds descendants at every depth', () => {
    expect([...descendantIds(rows, 'a')].sort()).toEqual(['b', 'c', 'd', 'f', 'p'])
    expect([...descendantIds(rows, 'c')]).toEqual(['d'])
  })

  it('stops on a loop', () => {
    expect([...descendantIds([row('a', 1, 'b'), row('b', 2, 'a')], 'a')]).toEqual(['b'])
  })

  it('offers parents that make no cycle', () => {
    expect(parentChoices(rows, 'c').map((r) => r.id)).toEqual(['a', 'b', 'x'])
    expect(parentChoices(rows, 'a').map((r) => r.id)).toEqual(['x'])
  })
})

describe('merged sub-issues', () => {
  const r = (id: string, number: number, parentId: string, extra: Partial<IssueRow> = {}) =>
    ({ id, number, parentId, key: number ? `A-${number}` : null, title: id, statusId: 's' , ...extra }) as IssueRow
  it('lists the server’s sub-issues, with this tab’s rows on top', () => {
    const server = [
      { id: 'b', key: 'A-12', title: 'b', statusId: 's' },
      { id: 'c', key: 'A-3', title: 'c', statusId: 's' },
      { id: 'm', key: 'A-5', title: 'm', statusId: 's' },
    ]
    const cache = new Map([['c', r('c', 3, 'p', { title: 'c renamed' })], ['m', r('m', 5, '')]])
    const rows = [r('n', 0, 'p'), r('x', 7, 'p'), r('f', 8, 'p', { failed: 'refused' })]
    const got = mergeSubIssues(server, rows, 'p', (id) => cache.get(id))
    expect(got.map((s) => [s.id, s.title])).toEqual([['c', 'c renamed'], ['x', 'x'], ['b', 'b'], ['n', 'n']])
  })
})
