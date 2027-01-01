import { act, cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { subscribeAnnouncer } from './announce'
import { boundCommands } from './commands/registry'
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

it('runs Undo on Ctrl+Z, but not while typing, with a menu open, or for another action', () => {
  const run = vi.fn()
  const press = (target: Element, more = {}) => fireEvent.keyDown(target, { key: 'z', ctrlKey: true, ...more })
  moved({ action: { label: 'Retry', run } })
  press(row())
  moved({ action: { label: 'Undo', undoes: true, run } })
  const field = document.body.appendChild(document.createElement('textarea'))
  press(field)
  field.remove()
  const menu = document.body.appendChild(document.createElement('div'))
  menu.setAttribute('role', 'menu')
  press(row())
  menu.remove()
  press(row(), { shiftKey: true })
  press(row(), { ctrlKey: false })
  expect(run).not.toHaveBeenCalled()
  // The browser must not take back typing somewhere else.
  expect(press(row())).toBe(false)
  expect(run).toHaveBeenCalledOnce()
  expect(text()).toBeUndefined()
  press(row())
  expect(run).toHaveBeenCalledOnce()
})

it('has a palette command that goes to Undo while it is offered', () => {
  const command = () => boundCommands().find((c) => c.id === 'undo.last')
  moved()
  expect(command()).toBeUndefined()
  moved({ action: { label: 'Undo', undoes: true, run: vi.fn() } })
  act(() => void command()!.run())
  expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Undo' }))
})

it('closes its own message only, and says a failure at once', () => {
  let close = () => {}
  act(() => { close = showMessage({ text: 'FEN-1 moved to Review' }) })
  moved({ text: 'Couldn’t undo', urgent: true })
  expect(said).toHaveBeenLastCalledWith('Couldn’t undo', 'assertive')
  act(() => close())
  expect(text()).toBe('Couldn’t undo')
})
