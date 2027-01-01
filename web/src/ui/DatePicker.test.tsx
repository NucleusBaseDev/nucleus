import { act, cleanup, fireEvent, render, screen } from '@testing-library/react'
import { useState } from 'react'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { DatePicker, type DatePickerProps } from './DatePicker'
import { MonthGrid } from './MonthGrid'

beforeEach(() => void vi.useFakeTimers({ now: new Date(2026, 11, 16, 12), toFake: ['Date'] }))
afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
  vi.useRealTimers()
})

const key = (k: string, more = {}) => fireEvent.keyDown(document.activeElement!, { key: k, ...more })
const at = () => (document.activeElement as HTMLElement).dataset.date

function Form(props: Partial<DatePickerProps>) {
  const [value, setValue] = useState(props.value ?? '2027-01-31')
  return (
    <form data-testid="form">
      <label htmlFor="due">Due date</label>
      <DatePicker id="due" name="due" {...props} value={value} onChange={setValue} />
    </form>
  )
}
const field = () => screen.getByRole('combobox', { name: 'Due date', hidden: true })
const sent = () => new FormData(screen.getByTestId<HTMLFormElement>('form')).get('due')

it('moves by day, week, month and year, and chooses with Enter', () => {
  render(<Form />)
  act(() => field().focus())
  key('ArrowDown')
  expect(at()).toBe('2027-01-31')
  key('PageDown')
  expect(at()).toBe('2027-02-28')
  key('ArrowRight')
  expect(at()).toBe('2027-03-01')
  key('ArrowUp')
  expect(at()).toBe('2027-02-22')
  key('PageUp', { shiftKey: true })
  expect(at()).toBe('2026-02-22')
  key('Enter')
  expect(screen.queryByRole('grid')).toBeNull()
  expect(sent()).toBe('2026-02-22')
})

it('marks today, chooses it, and clears', () => {
  render(<Form value="" />)
  fireEvent.click(field())
  expect(at()).toBe('2026-12-16')
  expect(document.activeElement?.getAttribute('aria-current')).toBe('date')
  // Nothing to clear yet.
  expect(screen.queryByRole('button', { name: 'Clear' })).toBeNull()
  fireEvent.click(screen.getByRole('button', { name: 'Today' }))
  expect(sent()).toBe('2026-12-16')
  fireEvent.click(field())
  fireEvent.click(screen.getByRole('button', { name: 'Clear' }))
  expect(sent()).toBe('')
})

it('offers no Clear when a date is needed, and keeps the value on Escape', () => {
  render(<Form required />)
  fireEvent.click(field())
  expect(screen.queryByRole('button', { name: 'Clear' })).toBeNull()
  key('ArrowLeft')
  key('Escape')
  expect(screen.queryByRole('grid')).toBeNull()
  expect(sent()).toBe('2027-01-31')
})

it("is the phone's own date input on the phone", () => {
  vi.stubGlobal('matchMedia', () => ({ matches: true, addEventListener: () => {}, removeEventListener: () => {} }))
  render(<Form />)
  const input = screen.getByLabelText<HTMLInputElement>('Due date')
  expect(input.type).toBe('date')
  fireEvent.change(input, { target: { value: '2027-02-01' } })
  expect(sent()).toBe('2027-02-01')
})

it('starts the week where the language does, and stays within the limits', () => {
  const onChoose = vi.fn()
  const { rerender } = render(<MonthGrid value="2026-12-16" onChoose={onChoose} locale="en-GB" min="2026-12-14" max="2026-12-20" />)
  const columns = () => screen.getAllByRole('columnheader').map((c) => c.textContent)
  expect(columns()[0]).toBe('MonMonday')
  act(() => screen.getByRole('gridcell', { selected: true }).focus())
  key('Home')
  expect(at()).toBe('2026-12-14')
  key('ArrowUp')
  expect(at()).toBe('2026-12-14')
  key('End')
  expect(at()).toBe('2026-12-20')
  fireEvent.click(screen.getByRole('gridcell', { name: /21 December 2026/ }))
  expect(onChoose).not.toHaveBeenCalled()
  expect(screen.getByRole('button', { name: 'Next month' }).getAttribute('aria-disabled')).toBe('true')
  rerender(<MonthGrid value="2026-12-16" onChoose={onChoose} locale="en-US" />)
  expect(columns()[0]).toBe('SunSunday')
  // December 2026 starts on a Tuesday.
  expect(screen.getAllByRole('row')[1].textContent).toBe('12345')
})

it('keeps the focus on the month buttons at the first and last month', () => {
  const choose = vi.fn()
  render(<MonthGrid value="2027-02-10" min="2027-01-20" max="2027-03-10" onChoose={choose} />)
  const previous = screen.getByRole('button', { name: 'Previous month' })
  act(() => previous.focus())
  fireEvent.click(previous)
  expect(document.activeElement).toBe(previous)
  expect(previous.getAttribute('aria-disabled')).toBe('true')
  fireEvent.click(previous)
  expect(screen.getByRole('grid', { name: 'January 2027' })).toBeTruthy()
})
