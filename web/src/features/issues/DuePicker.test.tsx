import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { useState } from 'react'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { DuePicker } from './DuePicker'

const onChoose = vi.fn()
beforeEach(() => void vi.useFakeTimers({ now: new Date(2026, 11, 16, 12), toFake: ['Date'] }))
afterEach(() => {
  cleanup()
  onChoose.mockClear()
  vi.unstubAllGlobals()
  vi.useRealTimers()
})

function Due({ value }: { value: string }) {
  const [open, setOpen] = useState(true)
  return (
    <DuePicker value={value} onChoose={onChoose} open={open} onOpenChange={setOpen}>
      <button type="button">Due</button>
    </DuePicker>
  )
}
const closed = () => expect(screen.queryByTestId('due-picker')).toBeNull()

it('opens on the month, and sets the day that is chosen in it', () => {
  render(<Due value="" />)
  const today = document.activeElement as HTMLElement
  expect(today.dataset.date).toBe('2026-12-16')
  expect(screen.queryByTestId('due-clear')).toBeNull()
  fireEvent.keyDown(today, { key: 'ArrowDown' })
  fireEvent.keyDown(document.activeElement!, { key: 'Enter' })
  expect(onChoose).toHaveBeenCalledExactlyOnceWith('2026-12-23')
  closed()
})

it.each([['Today', '2026-12-16'], ['Tomorrow', '2026-12-17'], ['Clear', '']])('%s sets it at once', (name, date) => {
  render(<Due value="2026-12-31" />)
  fireEvent.click(screen.getByRole('button', { name }))
  expect(onChoose).toHaveBeenCalledExactlyOnceWith(date)
  closed()
})

it('does not save the day it already has', () => {
  render(<Due value="2026-12-31" />)
  fireEvent.click(screen.getByRole('gridcell', { selected: true }))
  expect(onChoose).not.toHaveBeenCalled()
  closed()
})

it("waits for Set on the phone, whose picker reports every turn of its wheels", () => {
  vi.stubGlobal('matchMedia', () => ({ matches: true, addEventListener: () => {}, removeEventListener: () => {} }))
  render(<Due value="2026-12-31" />)
  const input = screen.getByLabelText<HTMLInputElement>('Due date', { selector: 'input' })
  expect(document.activeElement).toBe(input)
  expect(input.type).toBe('date')
  fireEvent.change(input, { target: { value: '2027-01-01' } })
  fireEvent.change(input, { target: { value: '2027-01-02' } })
  expect(onChoose).not.toHaveBeenCalled()
  fireEvent.click(screen.getByTestId('due-set'))
  expect(onChoose).toHaveBeenCalledExactlyOnceWith('2027-01-02')
  closed()
})
