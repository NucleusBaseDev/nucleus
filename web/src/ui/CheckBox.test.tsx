import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { CheckBox, RadioGroup } from './CheckBox'
import { FileButton } from './FileButton'
import { Switch } from './Switch'

afterEach(cleanup)

it('a check box is turned by its words, and described by its help', () => {
  const onChange = vi.fn()
  render(<CheckBox checked={false} onChange={onChange} help="Later too">Remember</CheckBox>)
  fireEvent.click(screen.getByText('Remember'))
  expect(onChange).toHaveBeenCalledExactlyOnceWith(true)
  const box = screen.getByRole('checkbox', { name: 'Remember' })
  expect(document.getElementById(box.getAttribute('aria-describedby')!)?.textContent).toBe('Later too')
})

it('does nothing while busy or locked, and stays focusable', () => {
  const onChange = vi.fn()
  render(
    <>
      <CheckBox checked onChange={onChange} busy>Box</CheckBox>
      <RadioGroup label="Group" options={[{ value: 'a', label: 'A' }, { value: 'b', label: 'B' }]} value="a" onChange={onChange} busy />
      <Switch checked onChange={onChange} busy>Saving</Switch>
      <Switch checked onChange={onChange} locked>Locked</Switch>
      <FileButton label="Logo" onChoose={onChange} busy />
    </>,
  )
  for (const control of [screen.getByRole('checkbox'), screen.getByRole('radio', { name: 'B' }), ...screen.getAllByRole('switch')]) {
    expect(control.getAttribute('aria-disabled')).toBe('true')
    expect((control as HTMLInputElement).disabled).toBe(false)
    fireEvent.click(control)
  }
  const file = screen.getByLabelText('Logo: choose file')
  expect(fireEvent.click(file)).toBe(false)
  expect(onChange).not.toHaveBeenCalled()
  expect(screen.getByRole<HTMLInputElement>('checkbox').checked).toBe(true)
})

it('a radio group has a name, one choice, and a value for its form', () => {
  const onChange = vi.fn()
  render(
    <form data-testid="form">
      <RadioGroup label="Mode" name="mode" options={[{ value: 'solo', label: 'Solo' }, { value: 'team', label: 'Team', help: 'With roles' }]} value="solo" onChange={onChange} />
    </form>,
  )
  expect(screen.getByRole('radiogroup', { name: 'Mode' })).toBeTruthy()
  expect(new FormData(screen.getByTestId<HTMLFormElement>('form')).get('mode')).toBe('solo')
  fireEvent.click(screen.getByText('Team'))
  expect(onChange).toHaveBeenCalledExactlyOnceWith('team')
})
