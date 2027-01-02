import type { Meta, StoryObj } from '@storybook/react-vite'
import { fn, userEvent, within } from 'storybook/test'
import { framedInDocs } from '../../.storybook/decorators'
import { MoreMenu } from './MoreMenu'

const meta = {
  component: MoreMenu,
  parameters: framedInDocs(260),
  args: {
    actions: [
      { label: 'Edit', run: fn(), testId: 'edit' },
      { label: 'Save version', run: fn(), keys: '⌘S', testId: 'save' },
      { label: 'Restore', run: fn(), disabled: true, testId: 'restore' },
      { label: 'History', run: fn(), checked: true, testId: 'history' },
      { label: 'Move to trash…', run: fn(), testId: 'trash' },
    ],
  },
} satisfies Meta<typeof MoreMenu>
export default meta
type Story = StoryObj<typeof meta>

export const Closed: Story = {}

export const Open: Story = {
  play: async ({ canvasElement }) => {
    await userEvent.click(within(canvasElement).getByRole('button', { name: 'More actions' }))
  },
}

/** A heading over some of them, as on the phone's issue. */
export const WithHeading: Story = {
  args: {
    actions: [
      { label: 'Edit', run: fn(), testId: 'edit' },
      { label: 'Previous issue', heading: '1 of 42', run: fn(), reason: 'This is the first issue.', testId: 'previous' },
      { label: 'Next issue', run: fn(), testId: 'next' },
    ],
  },
  play: Open.play,
}

/** Actions that say why they do nothing now, and a choice. */
export const WithChoice: Story = {
  args: {
    actions: [
      { label: 'Move up', run: fn(), reason: 'First here', testId: 'up' },
      { label: 'Move down', run: fn(), testId: 'down' },
      { label: 'Remove', run: fn(), testId: 'remove' },
    ],
    choice: { label: 'Kind', value: 'started', options: [{ value: 'unstarted', label: 'Not started' }, { value: 'started', label: 'Started' }], onChange: fn() },
  },
  play: Open.play,
}
