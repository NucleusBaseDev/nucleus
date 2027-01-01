import { act, cleanup, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { Claim } from './Claim'
import { formatSpan } from './dates'

const MINUTE = 60_000
const HOUR = 60 * MINUTE

beforeEach(() => {
  vi.useFakeTimers()
  vi.setSystemTime(new Date(2026, 11, 11, 9))
})
afterEach(() => {
  cleanup()
  vi.useRealTimers()
})

const ago = (ms: number) => new Date(Date.now() - ms).toISOString()
const pass = (ms: number) => act(() => void vi.advanceTimersByTime(ms))

it.each([
  [0, '1 min'], [-5 * MINUTE, '1 min'], [59.9 * MINUTE, '59 min'], [HOUR, '1 h'], [26.9 * HOUR, '26 h'], [47.9 * HOUR, '47 h'], [48 * HOUR, '2 days'], [80 * HOUR, '3 days'],
])('writes %d ms as %s', (ms, words) => {
  const now = new Date()
  expect(formatSpan(new Date(now.getTime() - ms), now)).toBe(words)
})

it('says who has the issue and since when they claimed it', () => {
  render(<Claim holder="Claude Code on EG-IN-029" claimedAt={ago(40 * MINUTE)} lastWriteAt={ago(MINUTE)} />)
  expect(screen.getByTestId('claim').textContent).toBe('Claude Code on EG-IN-029, 40 min')
  pass(MINUTE)
  expect(screen.getByTestId('claim').textContent).toBe('Claude Code on EG-IN-029, 41 min')
})

it('turns quiet by itself after 12 hours without a change, in words and with an icon', () => {
  render(<Claim holder="Claude Code" claimedAt={ago(20 * HOUR)} lastWriteAt={ago(12 * HOUR - MINUTE)} />)
  expect(screen.getByTestId('claim').hasAttribute('data-quiet')).toBe(false)
  pass(MINUTE)
  const quiet = screen.getByTestId('claim')
  expect(quiet.hasAttribute('data-quiet')).toBe(true)
  expect(quiet.textContent).toBe('Quiet for 12 h, claimed by Claude Code')
  expect(quiet.querySelector('svg')).not.toBeNull()
})
