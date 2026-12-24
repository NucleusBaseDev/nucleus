import { describe, expect, it } from 'vitest'
import { nestedOrder, nestedUnder, nestRows, openRows } from './issueNesting'
import type { IssueRow } from './issues'

const row = (id: string, parentId = '') => ({ id, parentId }) as IssueRow
const shape = (issues: IssueRow[]) => nestRows(issues).map((r) => `${r.depth} ${r.issue.id}`)

describe('sub-issues under their parent', () => {
  it('nests at every depth and keeps the given order among rows of one parent', () => {
    // The view's order has the sub-issues before, between and after their parents.
    const issues = [row('c2', 'a'), row('g', 'c1'), row('b'), row('a'), row('c1', 'a')]
    expect(shape(issues)).toEqual(['0 b', '0 a', '1 c2', '1 c1', '2 g'])
    expect(nestRows(issues).map((r) => r.below)).toEqual([0, 3, 0, 1, 0])
    // c2 has a sibling below it; c1 and g are the last of theirs.
    expect(nestRows(issues).map((r) => r.goesOn)).toEqual([[], [], [true], [false], [false, false]])
  })
  it('keeps a sub-issue in its own place while its parent is not among the issues', () => {
    expect(shape([row('b'), row('c', 'elsewhere'), row('a')])).toEqual(['0 b', '0 c', '0 a'])
  })
  it('never loses a row, even to a loop of parents', () => {
    expect(shape([row('a', 'b'), row('b', 'a'), row('c', 'c'), row('d')])).toEqual(['0 d', '0 a', '1 b', '0 c'])
  })
  it('hides what is below a closed parent, and holds it for the count', () => {
    const rows = nestRows([row('a'), row('c', 'a'), row('g', 'c'), row('b')])
    const open = openRows(rows, (id) => id === 'a')
    expect(open.map((r) => r.issue.id)).toEqual(['a', 'b'])
    expect(open[0].hidden?.map((r) => r.issue.id)).toEqual(['c', 'g'])
    // Closed without anything below it: an ordinary row.
    expect(openRows(rows, (id) => id === 'b')).toEqual(rows)
  })
  it('names the issues a row is nested under, nearest first', () => {
    const issues = [row('a', 'elsewhere'), row('c', 'a'), row('g', 'c')]
    expect(nestedUnder(issues, issues[2])).toEqual(['c', 'a'])
    expect(nestedUnder(issues, issues[0])).toEqual([])
    const loop = [row('a', 'b'), row('b', 'a')]
    expect(nestedUnder(loop, loop[0])).toEqual(['b'])
  })
  it('orders the groups for J and K, an issue of two groups once', () => {
    const both = row('c', 'a')
    expect(nestedOrder([
      { value: '1', name: 'One', issues: [both, row('b'), row('a')] },
      { value: '2', name: 'Two', issues: [both] },
    ])).toEqual(['b', 'a', 'c'])
  })
})
