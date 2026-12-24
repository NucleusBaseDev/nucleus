import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { ApiError } from './client'
import { outcomeOf, retryable, RetryTimers } from './queueRetry'

const server = (status: number) => new ApiError(status, 'unavailable', 'failed')

it.each([
  ['a lost connection', new TypeError('Failed to fetch'), 'retry'],
  ['no answer', new ApiError(0, 'unavailable', 'offline'), 'retry'],
  ['a server fault', server(503), 'retry'],
  ['a lost session', new ApiError(401, 'unauthenticated', 'sign in'), 'signedOut'],
  ['a stale edit', new ApiError(409, 'stale_revision', 'stale'), 'refused'],
  ['a refusal', new ApiError(400, 'validation', 'no'), 'refused'],
])('decides what %s means', (_, err, outcome) => {
  expect(outcomeOf(err, 0)).toBe(outcome)
  expect(retryable(err)).toBe(outcome === 'retry')
})

it('gives up on a server that keeps failing, never on a lost connection', () => {
  expect(outcomeOf(server(500), 6)).toBe('retry')
  expect(outcomeOf(server(500), 7)).toBe('failed')
  expect(outcomeOf(server(500), 1, 2)).toBe('failed')
  expect(outcomeOf(new TypeError('Failed to fetch'), 1000)).toBe('retry')
})

beforeEach(() => { vi.useFakeTimers() })
afterEach(() => { vi.useRealTimers() })

it('waits longer after each failure, and keeps the last delay', () => {
  const timers = new RetryTimers()
  const waited: number[] = []
  for (let i = 0; i < 8; i++) {
    const start = Date.now()
    timers.schedule('c', () => waited.push(Date.now() - start))
    vi.runAllTimers()
  }
  expect(waited).toEqual([500, 1000, 2000, 4000, 8000, 10_000, 10_000, 10_000])
  expect(timers.failures('c')).toBe(8)
  timers.forgetFailures('c')
  expect(timers.failures('c')).toBe(0)
})

it('sends nothing after a cancel or a reset, and counts failures through a cancel', () => {
  const timers = new RetryTimers([5])
  const send = vi.fn()
  timers.schedule('a', send)
  timers.schedule('b', send)
  timers.cancel('a')
  expect(timers.failures('a')).toBe(1)
  timers.reset()
  vi.runAllTimers()
  expect(send).not.toHaveBeenCalled()
  expect(timers.failures('b')).toBe(0)
})
