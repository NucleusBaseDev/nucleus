import { cleanup, render, screen } from '@testing-library/react'
import { afterEach, expect, it } from 'vitest'
import { CriteriaMeter } from './CriteriaMeter'

afterEach(cleanup)

it.each([
  // One bar for each.
  [3, 5, 3, 5], [0, 1, 0, 1], [8, 8, 8, 8],
  // Their share, from 9 on: some are never none, and not all never all.
  [1, 40, 1, 8], [20, 40, 4, 8], [39, 40, 7, 8], [40, 40, 8, 8],
])('draws %d of %d as %d of %d bars', (done, total, full, bars) => {
  render(<CriteriaMeter done={done} total={total} />)
  expect(screen.getByTestId('criteria-meter').textContent).toBe(`${done} of ${total} done`)
  const drawn = [...screen.getByTestId('criteria-bars').children]
  expect(drawn).toHaveLength(bars)
  expect(drawn.filter((b) => b.hasAttribute('data-done'))).toHaveLength(full)
})
