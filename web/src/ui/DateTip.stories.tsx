import type { Meta, StoryObj } from '@storybook/react-vite'
import { expect, screen, userEvent, waitFor, within } from 'storybook/test'
import { DateText } from './DateText'
import { DateTip } from './DateTip'

const meta = {
  component: DateTip,
  render: () => <p style={{ paddingTop: 48 }}>Due <DateText date="2026-12-31" exact tabStop /><DateTip /></p>,
} satisfies Meta<typeof DateTip>
export default meta
type Story = StoryObj<typeof meta>

const shown = () => waitFor(() => expect(screen.getByTestId('date-tip')).toHaveTextContent(/2026/))

export const OnFocus: Story = {
  play: async () => {
    await userEvent.tab()
    await shown()
  },
}

export const OnHover: Story = {
  play: async ({ canvasElement }) => {
    await userEvent.hover(within(canvasElement).getByRole('time'))
    await shown()
  },
}
