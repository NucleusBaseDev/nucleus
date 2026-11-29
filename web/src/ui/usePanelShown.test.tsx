import { act, cleanup, renderHook } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { usePanelShown } from './usePanelShown'

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
  window.localStorage.clear()
})

describe('usePanelShown', () => {
  it('starts shown, and the next screen opens as the last one was left', () => {
    const first = renderHook(() => usePanelShown('side'))
    expect(first.result.current[0]).toBe(true)
    act(() => first.result.current[1](false))
    expect(first.result.current[0]).toBe(false)
    first.unmount()
    const next = renderHook(() => usePanelShown('side'))
    expect(next.result.current[0]).toBe(false)
    act(() => next.result.current[1](true))
    expect(renderHook(() => usePanelShown('side')).result.current[0]).toBe(true)
  })

  it('remembers each panel by itself', () => {
    const side = renderHook(() => usePanelShown('side'))
    act(() => side.result.current[1](false))
    expect(renderHook(() => usePanelShown('navigation')).result.current[0]).toBe(true)
  })

  it('starts shown and still toggles when storage is unavailable', () => {
    const refuse = () => {
      throw new Error('denied')
    }
    vi.spyOn(Storage.prototype, 'getItem').mockImplementation(refuse)
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(refuse)
    const { result } = renderHook(() => usePanelShown('side'))
    expect(result.current[0]).toBe(true)
    act(() => result.current[1](false))
    expect(result.current[0]).toBe(false)
  })
})
