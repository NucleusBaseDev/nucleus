import { expect, test } from 'vitest'
import { rankAbove, rankBetween } from './rank'

test.each([
  ['500000000000', '500000000001'],
  ['500000000000', '500000000000V'],
  ['500000000000', '500000000000001'],
  ['500000000000V', '500000000000V1'],
  ['500000000000z', '500000000001'],
])('a rank between %s and %s sorts between them, again and again', (after, before) => {
  let low = after
  let high = before
  for (let n = 0; n < 20; n++) {
    const rank = rankBetween(low, high)!
    expect(rank > low && rank < high).toBe(true)
    if (n % 2) low = rank
    else high = rank
  }
})

test('one neighbour is enough', () => {
  expect(rankBetween('500000000000', undefined)! > '500000000000').toBe(true)
  expect(rankBetween(undefined, '500000000000V')! < '500000000000V').toBe(true)
  expect(rankBetween(undefined, undefined)).toBeUndefined()
})

test('neighbours that crossed: below the first', () => {
  expect(rankBetween('500000000005', '500000000001')! > '500000000005').toBe(true)
})

test('a rank above the first', () => {
  expect(rankAbove('500000000000')).toBe('499999999999')
  expect(rankAbove('500000000000V')).toBe('500000000000')
  expect(rankAbove('')).toBe('500000000000')
})
