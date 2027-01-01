import type { Meta, StoryObj } from '@storybook/react-vite'
import { fn, screen, userEvent } from 'storybook/test'
import { framedInDocs } from '../../.storybook/decorators'
import { Confirm } from './Confirm'

const meta = {
  component: Confirm,
  parameters: framedInDocs(320),
  args: {
    title: 'Move this page to the trash?',
    testId: 'confirm',
    action: 'Move to trash',
    children: 'You can restore it from the trash.',
    onCancel: fn(),
    onConfirm: fn(),
  },
} satisfies Meta<typeof Confirm>
export default meta
type Story = StoryObj<typeof meta>

export const Plain: Story = {}

/** The button stays off until the name is typed. */
export const TypeToConfirm: Story = {
  args: { title: 'Delete this folder?', action: 'Delete', children: 'Everything in it is deleted too.', typeToConfirm: 'Workshop' },
}

export const Busy: Story = { args: { busy: true, busyLabel: 'Moving…' } }

/** The action failed: the dialog says why and stays. */
export const Failed: Story = { args: { error: 'Couldn’t reach the server. Try again.' } }

export const NameTyped: Story = {
  args: TypeToConfirm.args,
  play: async () => {
    await userEvent.type(await screen.findByLabelText('Type Workshop to confirm'), 'Workshop')
  },
}
