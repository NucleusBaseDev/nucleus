import { afterEach, expect, it, vi } from 'vitest'
import { ApiError } from './client'
import type { CommandQueue } from './queue'
import { retryOnce, storedEditsKnown } from './reads'

afterEach(() => vi.useRealTimers())

it.each([
  ['a network error', new ApiError(0, 'unavailable', 'network error'), true],
  ['a server error', new ApiError(503, 'unavailable', 'down'), true],
  ['anything unexpected', new Error('broken'), true],
  ['a refusal', new ApiError(404, 'not_found', 'gone'), false],
])('reads again after %s once at most', (_, err, again) => {
  expect(retryOnce(0, err)).toBe(again)
  expect(retryOnce(1, err)).toBe(false)
})

it('waits for the stored edits, but no longer than 3 seconds', async () => {
  vi.useFakeTimers()
  const known = vi.fn()
  void storedEditsKnown({ loaded: new Promise(() => {}) } as unknown as CommandQueue).then(known)
  await vi.advanceTimersByTimeAsync(2999)
  expect(known).not.toHaveBeenCalled()
  await vi.advanceTimersByTimeAsync(1)
  expect(known).toHaveBeenCalledOnce()
})
