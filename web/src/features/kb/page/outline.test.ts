import { describe, expect, it } from 'vitest'
import { currentHeading, type HeadingPlace } from './currentHeading'
import { nestHeadings } from './nestHeadings'

describe('currentHeading', () => {
  // A box of 600 over a text of 2,000 scrolls up to 1,400: B is the last that gets to the line.
  const places: HeadingPlace[] = [{ id: 'A', top: 300 }, { id: 'B', top: 1200 }, { id: 'C', top: 1700 }, { id: 'D', top: 1900 }]
  const at = (scrolled: number, over: HeadingPlace[] = places, end = 1400) => currentHeading(over, { line: 100, scrolled, end })

  it('is the last heading above the line, and the first before any is', () => {
    expect([0, 199, 200, 1000, 1098, 1100].map((y) => at(y))).toEqual(['A', 'A', 'A', 'A', 'A', 'B'])
  })

  it('gives each heading near the end its turn, the last one at the very end', () => {
    const seen = Array.from({ length: 1401 }, (_, y) => at(y))
    expect([...new Set(seen)]).toEqual(['A', 'B', 'C', 'D'])
    expect(at(1400)).toBe('D')
    // A box that stops a fraction short of its end is at its end.
    expect(at(1399.4)).toBe('D')
    // Each once, so scrolling up gives the same ones in the other order.
    const changes = seen.filter((id, y) => id !== seen[y - 1])
    expect(changes).toEqual(['A', 'B', 'C', 'D'])
  })

  it('is the first heading of a page that doesn’t scroll, and none without headings', () => {
    expect(at(0, places, 0)).toBe('A')
    expect(at(0, [])).toBeUndefined()
  })
})

describe('nestHeadings', () => {
  const shape = (...levels: number[]) => {
    type Entry = ReturnType<typeof nestHeadings>[number]
    const draw = (entries: Entry[]): unknown[] => entries.map((e) => (e.under.length ? [e.id, draw(e.under)] : e.id))
    return draw(nestHeadings(levels.map((level, n) => ({ id: `${n}:h${level}`, level, text: '' }))))
  }

  it('puts lower headings under the one before them', () => {
    expect(shape(2, 3, 3, 2)).toEqual([['0:h2', ['1:h3', '2:h3']], '3:h2'])
  })

  it('takes one step for a skipped level, and starts again at a higher one', () => {
    expect(shape(3, 1, 4, 2)).toEqual(['0:h3', ['1:h1', ['2:h4', '3:h2']]])
  })
})
