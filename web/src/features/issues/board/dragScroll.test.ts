// @vitest-environment jsdom
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { createDragScroll } from './dragScroll'

/** A box that scrolls sideways up to `max`. */
function box(rect: DOMRect, max: number) {
  const el = document.createElement('div')
  let left = 0
  Object.defineProperty(el, 'scrollLeft', { get: () => left, set: (x: number) => { left = Math.max(0, Math.min(max, x)) } })
  el.getBoundingClientRect = () => rect
  return el
}

beforeEach(() => {
  vi.useFakeTimers()
})
afterEach(() => {
  vi.useRealTimers()
})

it('keeps scrolling the tabs under a still pointer, until they end or it stops', () => {
  const tabs = box(new DOMRect(0, 0, 400, 40), 30)
  const scrolled = vi.fn()
  const { follow, stop } = createDragScroll()
  follow(390, 20, tabs, null, scrolled)
  vi.advanceTimersByTime(200)
  expect(tabs.scrollLeft).toBe(30)
  expect(scrolled).toHaveBeenCalledWith(390, 20)
  // 14, 28, 30, and the step that finds the end.
  expect(scrolled).toHaveBeenCalledTimes(4)
  follow(10, 20, tabs, null, scrolled)
  stop()
  vi.advanceTimersByTime(200)
  expect(tabs.scrollLeft).toBe(30)
})

it('scrolls the columns a step for each move near their sides', () => {
  const columns = box(new DOMRect(0, 50, 1000, 500), 100)
  const { follow } = createDragScroll()
  follow(990, 200, null, columns, vi.fn())
  expect(columns.scrollLeft).toBe(14)
  follow(500, 200, null, columns, vi.fn())
  expect(columns.scrollLeft).toBe(14)
  follow(10, 200, null, columns, vi.fn())
  expect(columns.scrollLeft).toBe(0)
})
