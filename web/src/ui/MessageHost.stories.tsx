import type { Meta, StoryObj } from '@storybook/react-vite'
import { expect, fn, screen, userEvent } from 'storybook/test'
import { MessageHost } from './MessageHost'
import { dismissMessage, showMessage } from './showMessage'

const meta = {
  component: MessageHost,
  beforeEach: () => dismissMessage,
} satisfies Meta<typeof MessageHost>
export default meta
type Story = StoryObj<typeof meta>

const undo = fn()

export const WithAction: Story = {
  beforeEach: () => showMessage({ text: 'FEN-260 moved to Review', action: { label: 'Undo', undoes: true, run: undo } }),
}

/** Something to read only. */
export const Plain: Story = { beforeEach: () => showMessage({ text: 'Copied for your agent' }) }

/** F6 goes to it; it never takes the focus itself. */
export const Focused: Story = {
  beforeEach: WithAction.beforeEach,
  play: async () => {
    await expect(document.body).toHaveFocus()
    await userEvent.keyboard('{F6}')
    await expect(screen.getByRole('button', { name: 'Undo' })).toHaveFocus()
    await userEvent.tab()
    await expect(screen.getByRole('button', { name: 'Dismiss' })).toHaveFocus()
  },
}

export const Long: Story = {
  beforeEach: () => showMessage({ text: 'Moved “Everything we know about the boiler, the pump and the pipes of the second floor” to Maintenance, with the 14 pages and 3 folders in it', action: { label: 'Undo', undoes: true, run: undo } }),
}

/** The next one takes its place. */
export const Replaced: Story = {
  beforeEach: () => {
    showMessage({ text: 'FEN-260 moved to Review', action: { label: 'Undo', undoes: true, run: undo } })
    showMessage({ text: 'FEN-261 moved to Done', action: { label: 'Undo', undoes: true, run: undo } })
  },
  play: async () => {
    await expect(screen.getAllByTestId('message')).toHaveLength(1)
    await expect(screen.getByTestId('message')).toHaveTextContent('FEN-261')
  },
}

export const Phone: Story = { beforeEach: WithAction.beforeEach, globals: { viewport: { value: 'mobile2' } } }
