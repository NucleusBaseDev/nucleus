import { act, cleanup, render, screen } from '@testing-library/react'
import { Profiler } from 'react'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { DateText } from './DateText'
import { formatLongDate, formatLongMoment } from './dates'
import { DueText } from './DueText'

beforeEach(() => {
  vi.useFakeTimers()
  vi.setSystemTime(new Date(2026, 11, 11, 23, 30))
})
afterEach(() => {
  cleanup()
  vi.useRealTimers()
})

const pass = (ms: number) => act(() => void vi.advanceTimersByTime(ms))
const MINUTE = 60_000

it('says how long ago a moment was, then the full date for a screen reader', () => {
  const at = new Date(2026, 11, 11, 23, 30)
  render(<DateText at={at.toISOString()} data-testid="date" />)
  const date = screen.getByTestId('date')
  expect(date.tagName).toBe('TIME')
  expect(date.getAttribute('datetime')).toBe(at.toISOString())
  expect(date.textContent).toBe(`just now, ${formatLongMoment(at)}`)
  expect(date.dataset.fullDate).toBe(formatLongMoment(at))
  expect(date.hasAttribute('title')).toBe(false)
  expect(date.hasAttribute('tabindex')).toBe(false)
  pass(MINUTE)
  expect(date.textContent).toMatch(/^1 min ago, /)
  pass(4 * MINUTE)
  expect(date.textContent).toMatch(/^5 min ago, /)
})

it('changes at midnight, without a reload', () => {
  render(<><DateText at={new Date(2026, 11, 11, 20).getTime()} data-testid="moment" /><DateText at={new Date(2026, 11, 11, 20).getTime()} afterWord data-testid="after" /><DueText date="2026-12-11" late={false} /></>)
  pass(30 * MINUTE - 1)
  expect(screen.getByTestId('moment').textContent).toMatch(/^3 h ago, /)
  expect(screen.getByTestId('due-text').textContent).toBe(`Today, ${formatLongDate('2026-12-11')}`)
  pass(1)
  expect(screen.getByTestId('moment').textContent).toMatch(/^Yesterday, /)
  expect(screen.getByTestId('after').textContent).toMatch(/^yesterday, /)
  expect(screen.getByTestId('due-text').textContent).toMatch(/^Yesterday, /)
})

it('catches up when the tab is looked at again', () => {
  render(<DateText date="2026-12-12" data-testid="date" />)
  vi.setSystemTime(new Date(2026, 11, 12, 8))
  expect(screen.getByTestId('date').textContent).toMatch(/^Tomorrow, /)
  act(() => void document.dispatchEvent(new Event('visibilitychange')))
  expect(screen.getByTestId('date').textContent).toMatch(/^Today, /)
})

it('runs one timer for every date, draws only what changed, and stops with the last date', () => {
  const drawn = vi.fn()
  const view = render(
    <Profiler id="list" onRender={drawn}>
      {Array.from({ length: 20 }, (_, i) => <DateText key={i} date={`2026-12-${10 + i}`} />)}
    </Profiler>,
  )
  expect(vi.getTimerCount()).toBe(1)
  drawn.mockClear()
  pass(29 * MINUTE)
  expect(drawn).not.toHaveBeenCalled()
  view.unmount()
  expect(vi.getTimerCount()).toBe(0)
})

it('writes a record with its exact time, and says it once', () => {
  const at = new Date(2026, 11, 11, 20, 15, 42)
  render(<DateText at={at.toISOString()} exact data-testid="date" />)
  const date = screen.getByTestId('date')
  expect(date.querySelector('[aria-hidden]')?.textContent).toContain(':15:42')
  expect(date.lastElementChild?.textContent).toBe(formatLongMoment(at, { seconds: true }))
})

it('draws nothing for a missing time, and a value that is no date as it is', () => {
  const { container } = render(<><DateText at="x" /><DateText date="later" /></>)
  expect(container.innerHTML).toBe('later')
})

it('writes a due date against the day the server names, and says when it is overdue', () => {
  render(<DueText date="2026-11-23" late today="2026-12-25" />)
  const due = screen.getByTestId('due-text')
  expect(due.textContent).toBe(`32 days ago, ${formatLongDate('2026-11-23')}, overdue`)
  expect(due.dataset.overdue).toBe('')
})
