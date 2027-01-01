import type { Meta, StoryObj } from '@storybook/react-vite'
import { Dialog } from 'radix-ui'
import { useState } from 'react'
import { expect, fn, screen, userEvent, waitFor } from 'storybook/test'
import { framedInDocs } from '../../.storybook/decorators'
import { DatePicker } from './DatePicker'
import dialog from './dialog.module.css'
import field from './field.module.css'

const meta = {
  component: DatePicker,
  parameters: framedInDocs(420),
  args: { id: 'due', value: '2026-12-31', onChange: fn() },
  render: function Chosen(args) {
    const [value, setValue] = useState(args.value)
    return (
      <div style={{ maxWidth: 260 }}>
        <label className={field.fieldLabel} htmlFor="due">Due date</label>
        <DatePicker {...args} value={value} onChange={setValue} />
        {args.invalid && <p className={field.fieldError} id="due-problem">Choose a date.</p>}
      </div>
    )
  },
} satisfies Meta<typeof DatePicker>
export default meta
type Story = StoryObj<typeof meta>

export const Empty: Story = { args: { value: '' } }

export const Filled: Story = {}

export const Focused: Story = {
  play: async () => {
    await userEvent.tab()
    await expect(screen.getByRole('combobox', { name: 'Due date' })).toHaveFocus()
  },
}

/** From the keyboard: an arrow opens it on the chosen day, and the arrows move. */
export const Open: Story = {
  play: async () => {
    await userEvent.tab()
    await userEvent.keyboard('{ArrowDown}')
    await expect(await screen.findByRole('gridcell', { selected: true })).toHaveFocus()
    await userEvent.keyboard('{ArrowLeft}')
    await expect(screen.getByRole('gridcell', { name: /30/ })).toHaveFocus()
  },
}

export const Invalid: Story = { args: { value: '', required: true, invalid: true, 'aria-describedby': 'due-problem' } }

export const Disabled: Story = { args: { disabled: true } }

export const Busy: Story = { args: { busy: true } }

/** The phone's own date picker opens from it. */
export const Phone: Story = { globals: { viewport: { value: 'mobile2' } } }

export const PhoneEmpty: Story = { args: { value: '' }, globals: Phone.globals }

/** In a dialog: Esc closes only the month, and the keys choose. */
export const InADialog: Story = {
  render: function Asked(args) {
    const [value, setValue] = useState(args.value)
    return (
      <Dialog.Root defaultOpen>
        <Dialog.Portal>
          <Dialog.Overlay className={dialog.scrim} />
          <Dialog.Content className={dialog.dialogBox} aria-describedby={undefined}>
            <Dialog.Title className={dialog.dialogTitle}>Plan this issue</Dialog.Title>
            <DatePicker {...args} id={undefined} aria-label="Due date" value={value} onChange={setValue} />
          </Dialog.Content>
        </Dialog.Portal>
      </Dialog.Root>
    )
  },
  play: async () => {
    const due = await screen.findByRole('combobox', { name: 'Due date' })
    await userEvent.click(due)
    await waitFor(() => expect(screen.getByRole('gridcell', { selected: true })).toHaveFocus())
    await userEvent.keyboard('{Escape}')
    await waitFor(() => expect(due).toHaveFocus())
    await userEvent.click(due)
    await waitFor(() => expect(screen.getByRole('gridcell', { selected: true })).toHaveFocus())
    await userEvent.keyboard('{ArrowLeft}{Enter}')
    await waitFor(() => expect(due).toHaveFocus())
    await expect(due).toHaveTextContent('30')
    await expect(screen.getByRole('dialog', { name: 'Plan this issue' })).toBeVisible()
  },
}
