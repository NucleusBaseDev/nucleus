import type { Meta, StoryObj } from '@storybook/react-vite'
import { ClockIcon } from './icons'
import { Pill } from './Pill'

const meta = { component: Pill } satisfies Meta<typeof Pill>
export default meta
type Story = StoryObj<typeof meta>

/** The status of an issue that waits for a person. */
export const Waits: Story = { args: { tone: 'waits', children: 'To check' } }

/** Nothing has happened for a while. */
export const Quiet: Story = { args: { tone: 'quiet', icon: <ClockIcon size={12} />, children: 'Quiet for 26 h' } }

/** A long status name is cut by its place. */
export const LongName: Story = {
  args: { tone: 'waits', children: 'Waiting for somebody in the other team to look at it' },
  decorators: [(Story) => <div style={{ width: 160 }}><Story /></div>],
}
