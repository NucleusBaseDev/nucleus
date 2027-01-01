import { describe, expect, it } from 'vitest'
import { byName, compareNames, comparePaths } from './nameOrder'

// The server's test reads the same names (internal/kb/name_order_test.go).
const files = import.meta.glob<string[]>('../../../internal/kb/testdata/name-order.json', { eager: true, import: 'default' })
const names = files['../../../internal/kb/testdata/name-order.json']

describe('the order of folder and page names', () => {
  it('is the one the server lists them in', () => {
    expect(names.length).toBeGreaterThan(50)
    const wrong = names.flatMap((a, i) =>
      names.filter((b, j) => Math.sign(compareNames(a, b)) !== Math.sign(i - j)).map((b) => `${a} | ${b}`),
    )
    expect(wrong).toEqual([])
  })

  it('ends in the id for equal names, and follows a rename', () => {
    const [a, b] = [{ id: 'a', name: 'Plan 2' }, { id: 'b', name: 'plan 2' }]
    expect([b, a].sort(byName)).toEqual([a, b])
    a.name = 'Plan 10'
    expect([a, b].sort(byName)).toEqual([b, a])
  })

  it('compares paths folder by folder', () => {
    const paths = [[], ['2 Plan'], ['2 Plan', 'Old'], ['2 Plan B'], ['10 Release'], ['10 Release', '1']]
    expect([...paths].reverse().sort(comparePaths)).toEqual(paths)
  })
})
