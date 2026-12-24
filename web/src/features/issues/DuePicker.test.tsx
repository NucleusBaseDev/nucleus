import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { useState } from 'react'
import { afterEach, expect, it, vi } from 'vitest'
import { DuePicker } from './DuePicker'

afterEach(cleanup)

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
