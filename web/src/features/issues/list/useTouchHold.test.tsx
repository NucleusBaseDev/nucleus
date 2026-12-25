// @vitest-environment jsdom
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { HOLD_MS } from '../touchHold'
import { useTouchHold } from './useTouchHold'

const onHold = vi.fn()

function Row() {
  const { held, press } = useTouchHold(onHold)
  return <button type="button" aria-pressed={held} onPointerDown={press}>Cedar</button>
}

const row = () => screen.getByRole('button')
const at = (y: number, pointerType = 'touch') => ({ clientX: 100, clientY: y, pointerType, button: 0 })
const hold = () => act(() => vi.advanceTimersByTime(HOLD_MS))
const isHeld = () => row().getAttribute('aria-pressed') === 'true'

beforeEach(() => {
  vi.useFakeTimers()
  vi.clearAllMocks()
  render(<Row />)
})
afterEach(() => {
  cleanup()
  vi.useRealTimers()
})

it('hears of a finger held still once it is let go, and cancels the end of that touch only', () => {
  fireEvent.pointerDown(row(), at(10))
  hold()
  expect(isHeld()).toBe(true)
  expect(onHold).not.toHaveBeenCalled()
  fireEvent.pointerUp(window, at(10))
  expect(isHeld()).toBe(false)
  expect(onHold).toHaveBeenCalledOnce()
  // A canceled touch end brings no click, which would open the issue.
  expect(fireEvent.touchEnd(row())).toBe(false)
  expect(fireEvent.touchEnd(row())).toBe(true)
})

it('leaves a tap, a swipe, a scroll and a mouse alone', () => {
  fireEvent.pointerDown(row(), at(10))
  fireEvent.pointerUp(window, at(10))
  hold()
  expect(isHeld()).toBe(false)

  fireEvent.pointerDown(row(), at(10))
  fireEvent.pointerMove(window, at(30))
  hold()
  expect(isHeld()).toBe(false)
  fireEvent.pointerUp(window, at(30))

  // Held first, then scrolled: the browser takes the pointer.
  fireEvent.pointerDown(row(), at(10))
  hold()
  fireEvent.pointerCancel(window, at(10))
  expect(isHeld()).toBe(false)
  fireEvent.pointerUp(window, at(10))

  fireEvent.pointerDown(row(), at(10, 'mouse'))
  hold()
  expect(isHeld()).toBe(false)
  fireEvent.pointerUp(window, at(10, 'mouse'))
  expect(onHold).not.toHaveBeenCalled()
})
