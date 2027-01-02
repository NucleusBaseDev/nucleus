import { act, cleanup, renderHook } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { TABLET } from './breakpoints'
import { usePanelShown } from './usePanelShown'

/** A window that is a tablet's or wide, and turns from one into the other. */
function aWindow(tablet: boolean) {
  const tell = new Set<() => void>()
  const now = { tablet }
  vi.stubGlobal('matchMedia', (query: string) => ({
    get matches() { return query === TABLET && now.tablet },
    addEventListener: (_: string, fn: () => void) => tell.add(fn),
    removeEventListener: (_: string, fn: () => void) => tell.delete(fn),
  }))
  return (to: boolean) => act(() => {
    now.tablet = to
    for (const fn of tell) fn()
  })
}

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
  window.localStorage.clear()
})

describe('usePanelShown', () => {
  it('starts shown, and the next screen opens as the last one was left', () => {
    const first = renderHook(() => usePanelShown('side', 'here'))
    expect(first.result.current[0]).toBe(true)
    act(() => first.result.current[1](false))
    expect(first.result.current[0]).toBe(false)
    first.unmount()
    const next = renderHook(() => usePanelShown('side', 'here'))
    expect(next.result.current[0]).toBe(false)
    act(() => next.result.current[1](true))
    expect(renderHook(() => usePanelShown('side', 'here')).result.current[0]).toBe(true)
  })

  it('remembers each panel by itself', () => {
    const side = renderHook(() => usePanelShown('side', 'here'))
    act(() => side.result.current[1](false))
    expect(renderHook(() => usePanelShown('navigation', 'here')).result.current[0]).toBe(true)
  })

  it('starts shown and still toggles when storage is unavailable', () => {
    const refuse = () => {
      throw new Error('denied')
    }
    vi.spyOn(Storage.prototype, 'getItem').mockImplementation(refuse)
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(refuse)
    const { result } = renderHook(() => usePanelShown('side', 'here'))
    expect(result.current[0]).toBe(true)
    act(() => result.current[1](false))
    expect(result.current[0]).toBe(false)
  })

  it('starts hidden on a tablet, whatever the wide screen remembers, and stores nothing there', () => {
    aWindow(true)
    const { result } = renderHook(() => usePanelShown('side', 'here'))
    expect(result.current[0]).toBe(false)
    expect(result.current[2]).toBe(true)
    act(() => result.current[1](true))
    expect(result.current[0]).toBe(true)
    expect(localStorage.length).toBe(0)
    expect(renderHook(() => usePanelShown('side', 'here')).result.current[0]).toBe(false)
  })

  it.each([true, false])('brings the wide screen’s choice back (%s), and starts hidden each time the window is a tablet’s', (choice) => {
    const turn = aWindow(false)
    const { result } = renderHook(() => usePanelShown('side', 'here'))
    act(() => result.current[1](choice))
    turn(true)
    expect(result.current[0]).toBe(false)
    act(() => result.current[1](true))
    turn(false)
    expect(result.current[0]).toBe(choice)
    turn(true)
    expect(result.current[0]).toBe(false)
  })

  it('on a tablet hides with the next screen, and stays hidden on the way back', () => {
    aWindow(true)
    const { result, rerender } = renderHook(({ place }) => usePanelShown('navigation', place), { initialProps: { place: 'one' } })
    act(() => result.current[1](true))
    rerender({ place: 'two' })
    expect(result.current[0]).toBe(false)
    rerender({ place: 'one' })
    expect(result.current[0]).toBe(false)
  })
})
