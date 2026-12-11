import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { useState } from 'react'
import { afterEach, expect, it, vi } from 'vitest'
import { DuePicker } from './DuePicker'
import { FilterPicker } from './FilterPicker'

afterEach(cleanup)

const people = [
  { value: '', name: 'Unassigned' },
  { value: 'u1', name: 'Ana' },
  { value: 'u2', name: 'Bo' },
  { value: 'u3', name: 'Zoë' },
]

function Picker({ multiple = false, onChoose }: { multiple?: boolean; onChoose: (v: string) => void }) {
  const [open, setOpen] = useState(true)
  return (
    <FilterPicker label="Assignee" testId="picker" placeholder="Filter people" options={people} selected={['u2']} multiple={multiple} onChoose={onChoose} open={open} onOpenChange={setOpen}>
      <button type="button">Assignee</button>
    </FilterPicker>
  )
}

it('filters as you type, ignoring case and accents, and chooses with the keys', () => {
  const onChoose = vi.fn()
  render(<Picker onChoose={onChoose} />)
  const input = screen.getByRole('combobox', { name: 'Assignee' })
  expect(screen.getAllByRole('option')).toHaveLength(4)
  // Opens on the current choice.
  expect(input.getAttribute('aria-activedescendant')).toBe(screen.getByRole('option', { name: 'Bo' }).id)
  expect(screen.getByRole('option', { name: 'Bo' }).getAttribute('aria-selected')).toBe('true')
  fireEvent.change(input, { target: { value: 'zo' } })
  expect(screen.getAllByRole('option').map((o) => o.textContent)).toEqual(['Zoë'])
  fireEvent.keyDown(input, { key: 'Enter' })
  expect(onChoose).toHaveBeenCalledWith('u3')
  // A single choice closes the picker.
  expect(screen.queryByTestId('picker')).toBeNull()
})

it('keeps a multiple-choice picker open, moving with the arrows', () => {
  const onChoose = vi.fn()
  render(<Picker multiple onChoose={onChoose} />)
  const input = screen.getByRole('combobox', { name: 'Assignee' })
  expect(screen.getByRole('listbox').getAttribute('aria-multiselectable')).toBe('true')
  fireEvent.keyDown(input, { key: 'ArrowDown' })
  fireEvent.keyDown(input, { key: 'Enter' })
  expect(onChoose).toHaveBeenCalledWith('u1')
  fireEvent.keyDown(input, { key: 'ArrowUp' })
  fireEvent.keyDown(input, { key: 'ArrowUp' })
  fireEvent.keyDown(input, { key: 'Enter' })
  expect(onChoose).toHaveBeenLastCalledWith('u3')
  expect(screen.getByTestId('picker')).toBeTruthy()
  fireEvent.change(input, { target: { value: 'nobody' } })
  expect(screen.getByText('Nothing matches.')).toBeTruthy()
})

function Due({ value, onChoose }: { value: string; onChoose: (d: string) => void }) {
  const [open, setOpen] = useState(true)
  return (
    <DuePicker value={value} onChoose={onChoose} open={open} onOpenChange={setOpen}>
      <button type="button">Due</button>
    </DuePicker>
  )
}

it('sets a typed due date, and clears one', () => {
  const onChoose = vi.fn()
  const { unmount } = render(<Due value="" onChoose={onChoose} />)
  expect(screen.queryByTestId('due-clear')).toBeNull()
  fireEvent.change(screen.getByLabelText('Due date', { selector: 'input' }), { target: { value: '2026-12-31' } })
  fireEvent.click(screen.getByTestId('due-set'))
  expect(onChoose).toHaveBeenCalledWith('2026-12-31')
  expect(screen.queryByTestId('due-picker')).toBeNull()
  unmount()
  render(<Due value="2026-12-31" onChoose={onChoose} />)
  fireEvent.click(screen.getByTestId('due-clear'))
  expect(onChoose).toHaveBeenLastCalledWith('')
})
