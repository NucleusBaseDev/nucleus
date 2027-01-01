import type { Meta, StoryObj } from '@storybook/react-vite'
import { Dialog } from 'radix-ui'
import { useState } from 'react'
import { expect, fn, screen, userEvent, waitFor } from 'storybook/test'
import { framedInDocs } from '../../.storybook/decorators'
import dialog from './dialog.module.css'
import field from './field.module.css'
import { LabelDot } from './LabelDot'
import { Select } from './Select'

const ROLES = [
  { value: 'viewer', label: 'Viewer' },
  { value: 'editor', label: 'Editor' },
  { value: 'admin', label: 'Admin' },
  { value: 'owner', label: 'Owner, set by the organization', disabled: true },
]

const meta = {
  component: Select,
  parameters: framedInDocs(300),
  args: { id: 'role', options: ROLES, value: 'editor', onChange: fn() },
  render: function Chosen(args) {
    const [value, setValue] = useState(args.value)
    return (
      <div style={{ maxWidth: 260 }}>
        <label className={field.fieldLabel} htmlFor="role">Role</label>
        <Select {...args} value={value} onChange={setValue} />
        {args.invalid && <p className={field.fieldError} id="role-problem">Choose a role.</p>}
      </div>
    )
  },
} satisfies Meta<typeof Select<string>>
export default meta
type Story = StoryObj<typeof meta>

export const Empty: Story = { args: { value: '' } }

export const Filled: Story = {}

export const Focused: Story = {
  play: async () => {
    await userEvent.tab()
    await expect(screen.getByRole('combobox', { name: 'Role' })).toHaveFocus()
  },
}

/** From the keyboard: an arrow opens it, a letter goes to the option, Enter chooses. */
export const Open: Story = {
  play: async () => {
    await userEvent.tab()
    await userEvent.keyboard('{ArrowDown}')
    await expect(await screen.findByRole('option', { name: 'Editor' })).toHaveFocus()
    await userEvent.keyboard('v')
    await expect(screen.getByRole('option', { name: 'Viewer' })).toHaveFocus()
  },
}

/** More than eight: typing filters, and the search field says what it found. */
export const Searched: Story = {
  args: { options: ['Ana', 'Ben', 'Cleo', 'Dev', 'Emma', 'Finn', 'Gita', 'Hugo', 'Ines', 'Élodie'].map((name) => ({ value: name, label: name })), value: 'Ben' },
  play: async () => {
    await userEvent.tab()
    await userEvent.keyboard('{ArrowDown}')
    await expect(await screen.findByRole('combobox', { name: 'Role', expanded: true })).toHaveFocus()
    await userEvent.keyboard('el')
    await expect(screen.getByRole('option')).toHaveTextContent('Élodie')
  },
}

export const SearchedNothing: Story = {
  args: Searched.args,
  play: async () => {
    await userEvent.tab()
    await userEvent.keyboard('z')
    await expect(await screen.findByText('Nothing matches.')).toBeVisible()
  },
}

export const WithIcons: Story = {
  args: { value: 'r', options: [{ value: 'v', label: 'Design', icon: <LabelDot color="violet" /> }, { value: 'r', label: 'Regression', icon: <LabelDot color="red" /> }] },
}

export const Invalid: Story = { args: { value: '', required: true, invalid: true, 'aria-describedby': 'role-problem' } }

export const Disabled: Story = { args: { disabled: true } }

export const Busy: Story = { args: { busy: true } }

/** The phone's own picker opens from it. */
export const Phone: Story = {
  globals: { viewport: { value: 'mobile2' } },
  play: async () => {
    const select = await screen.findByRole('combobox', { name: 'Role' })
    await userEvent.selectOptions(select, 'admin')
    await expect(select).toHaveValue('admin')
  },
}

export const PhoneEmpty: Story = { args: { value: '' }, globals: Phone.globals }

/** In a dialog: Esc closes only the list, and the dialog keeps the focus. */
export const InADialog: Story = {
  render: function Asked(args) {
    const [value, setValue] = useState(args.value)
    return (
      <Dialog.Root defaultOpen>
        <Dialog.Portal>
          <Dialog.Overlay className={dialog.scrim} />
          <Dialog.Content className={dialog.dialogBox} aria-describedby={undefined}>
            <Dialog.Title className={dialog.dialogTitle}>Add a member</Dialog.Title>
            <Select {...args} id={undefined} aria-label="Role" value={value} onChange={setValue} />
          </Dialog.Content>
        </Dialog.Portal>
      </Dialog.Root>
    )
  },
  play: async () => {
    const role = await screen.findByRole('combobox', { name: 'Role' })
    await userEvent.click(role)
    await expect(await screen.findByRole('option', { name: 'Editor' })).toHaveFocus()
    await userEvent.keyboard('{Escape}')
    await expect(screen.queryByRole('listbox')).toBeNull()
    await waitFor(() => expect(role).toHaveFocus())
    await userEvent.click(role)
    await userEvent.click(await screen.findByRole('option', { name: 'Admin' }))
    await waitFor(() => expect(role).toHaveFocus())
    await expect(role).toHaveTextContent('Admin')
    await expect(screen.getByRole('dialog', { name: 'Add a member' })).toBeVisible()
  },
}
