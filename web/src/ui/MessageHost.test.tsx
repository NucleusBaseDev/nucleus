import { act, cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { subscribeAnnouncer } from './announce'
import { MessageHost } from './MessageHost'
import { dismissMessage, showMessage, viewChanged } from './showMessage'

const said = vi.fn()
let quiet = () => {}
beforeEach(() => {
  said.mockClear()
  quiet = subscribeAnnouncer(said)
  render(<><button type="button">A row</button><MessageHost /></>)
  screen.getByRole('button', { name: 'A row' }).focus()
})
afterEach(() => {
  act(dismissMessage)
  quiet()
  cleanup()
})

const row = () => screen.getByRole('button', { name: 'A row' })
const moved = (more = {}) => act(() => showMessage({ text: 'FEN-1 moved to Review', ...more }))
const text = () => screen.queryByTestId('message')?.textContent

it('shows one message at a time, says it politely and leaves the focus alone', () => {
  moved()
  expect(said).toHaveBeenLastCalledWith('FEN-1 moved to Review', 'polite')
  expect(document.activeElement).toBe(row())
  act(() => showMessage({ text: 'FEN-2 moved to Done' }))
  expect(screen.getAllByTestId('message')).toHaveLength(1)
  expect(text()).toBe('FEN-2 moved to Done')
  fireEvent.click(screen.getByRole('button', { name: 'Dismiss' }))
  expect(text()).toBeUndefined()
})

it('F6 goes to it and back; Esc dismisses it and gives the focus back', () => {
  moved({ action: { label: 'Undo', run: vi.fn() } })
  const f6 = () => fireEvent.keyDown(document.activeElement!, { key: 'F6' })
  f6()
  expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Undo' }))
  f6()
  expect(document.activeElement).toBe(row())
  f6()
  fireEvent.keyDown(document.activeElement!, { key: 'Escape' })
  expect(text()).toBeUndefined()
  expect(document.activeElement).toBe(row())
})

it('runs its action once it is gone and the focus is back', () => {
  const run = vi.fn(() => {
    expect(document.activeElement).toBe(row())
    showMessage({ text: 'Too late to undo' })
  })
  moved({ action: { label: 'Undo', run } })
  fireEvent.keyDown(row(), { key: 'F6' })
  fireEvent.click(screen.getByRole('button', { name: 'Undo' }))
  expect(run).toHaveBeenCalledOnce()
  expect(text()).toBe('Too late to undo')
})

it('keeps the focus when the button that has it goes', () => {
  moved({ action: { label: 'Undo', run: vi.fn() } })
  fireEvent.keyDown(row(), { key: 'F6' })
  moved()
  expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Dismiss' }))
  act(viewChanged)
  expect(document.activeElement).toBe(row())
})

it('goes when the view changes, or one view later when what happened opened it', () => {
  moved()
  act(viewChanged)
  expect(text()).toBeUndefined()
  moved({ staysForNextView: true })
  act(viewChanged)
  expect(text()).toBe('FEN-1 moved to Review')
  act(viewChanged)
  expect(text()).toBeUndefined()
})
