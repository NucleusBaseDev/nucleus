import { cleanup, renderHook } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { useSaveOnLeave } from './useSaveOnLeave'

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
})

const becomes = (state: DocumentVisibilityState) => {
  vi.spyOn(document, 'visibilityState', 'get').mockReturnValue(state)
  document.dispatchEvent(new Event('visibilitychange'))
}

it('saves with keepalive when the tab is hidden or closing, and not when it shows again', () => {
  const save = vi.fn()
  renderHook(() => useSaveOnLeave(save))
  becomes('visible')
  expect(save).not.toHaveBeenCalled()
  becomes('hidden')
  window.dispatchEvent(new Event('pagehide'))
  expect(save.mock.calls).toEqual([[true], [true]])
})

it('saves through the previous function when it is replaced, then listens with the new one', () => {
  const [first, next] = [vi.fn(), vi.fn()]
  const { rerender } = renderHook(({ save }) => useSaveOnLeave(save), { initialProps: { save: first } })
  rerender({ save: next })
  expect(first.mock.calls).toEqual([[false]])
  becomes('hidden')
  expect(first).toHaveBeenCalledTimes(1)
  expect(next.mock.calls).toEqual([[true]])
})

it('saves once when the screen goes away, then listens no more', () => {
  const save = vi.fn()
  const { unmount } = renderHook(() => useSaveOnLeave(save))
  unmount()
  expect(save.mock.calls).toEqual([[false]])
  becomes('hidden')
  window.dispatchEvent(new Event('pagehide'))
  expect(save).toHaveBeenCalledTimes(1)
})

it('asks the browser to warn on close only when the backup fails', () => {
  const save = vi.fn(() => false)
  renderHook(() => useSaveOnLeave(save))
  const blocked = new Event('beforeunload', { cancelable: true })
  expect(window.dispatchEvent(blocked)).toBe(false)
  expect(blocked.defaultPrevented).toBe(true)
  expect(save).toHaveBeenCalledWith(true)
  save.mockReturnValue(true)
  const safe = new Event('beforeunload', { cancelable: true })
  expect(window.dispatchEvent(safe)).toBe(true)
})
