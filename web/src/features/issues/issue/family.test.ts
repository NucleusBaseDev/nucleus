import { expect, it } from 'vitest'
import type { IssueRef, IssueRow } from '../../../data/issues'
import { issueFamily } from './family'

const row = (id: string, over: Partial<IssueRow> = {}) => ({ id, number: Number(id), key: `PRJ-${id}`, title: `Issue ${id}`, ...over }) as IssueRow
const rows = [row('1', { parentId: '4' }), row('2', { parentId: '1' }), row('3', { parentId: '2' }), row('4'), row('5', { parentId: '1', failed: 'Refused' })]
const family = (over: Partial<Parameters<typeof issueFamily>[0]> = {}) =>
  issueFamily({ issues: { issue: (_org, id) => rows.find((r) => r.id === id) }, orgId: 'org', issue: rows[0], rows, complete: true, ...over })

it('finds the sub-issues at every depth, only when the whole list is there', () => {
  expect(family().subs.map((r) => r.id)).toEqual(['2'])
  expect(family().descendants?.map((r) => r.id)).toEqual(['2', '3'])
  expect(family({ complete: false }).descendants).toBeNull()
})

it('offers as parent no issue below this one, and none first', () => {
  expect(family().parentOptions).toEqual([{ value: '', name: 'No parent' }, { value: '4', name: 'PRJ-4 Issue 4' }])
})

it('names the parent from the cache, else from the server while it is still the parent', () => {
  const server = { id: '1', projectId: 'p1', parent: { id: '9', key: 'PRJ-9', title: 'Far away' } } as IssueRef
  expect(family({ server }).parent).toEqual({ key: 'PRJ-4', title: 'Issue 4' })
  expect(family({ server, issue: row('1', { parentId: '9' }) }).parent).toEqual({ key: 'PRJ-9', title: 'Far away' })
  // Moved in this tab since the server was read.
  expect(family({ server, issue: row('1') }).parent).toBeUndefined()
})
