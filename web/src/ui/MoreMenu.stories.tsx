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
