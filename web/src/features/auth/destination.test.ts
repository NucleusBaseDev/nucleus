import { expect, it } from 'vitest'
import { safeDestination } from './destination'

it('accepts local deep links and rejects redirects to another origin', () => {
  expect(safeDestination('/o/one/issue/ABC-1?version=two#part')).toBe('/o/one/issue/ABC-1?version=two#part')
  for (const value of ['https://other.example/', '//other.example/', '/\\other.example/', '/login', '/setup', '/\nexample']) {
    expect(safeDestination(value)).toBeUndefined()
  }
})
