import type { Meta, StoryObj } from '@storybook/react-vite'
import { ChevronUpIcon, ClockIcon, LockIcon } from './icons'
import { Pill } from './Pill'

const meta = { component: Pill } satisfies Meta<typeof Pill>
export default meta
type Story = StoryObj<typeof meta>

/** The status of an issue that waits for a person. */
export const Waits: Story = { args: { tone: 'waits', children: 'To check' } }

/** Nothing has happened for a while. */
export const Quiet: Story = { args: { tone: 'quiet', icon: <ClockIcon size={12} />, children: 'Quiet for 26 h' } }

/** A setting with a value of this level's own. */
export const SetHere: Story = { args: { tone: 'set', children: 'Set here' } }

/** A setting whose value comes from a level above. */
export const Inherited: Story = { args: { tone: 'neutral', icon: <ChevronUpIcon size={12} />, children: 'From Nucleus Dev' } }

/** A setting that a level above has locked. */
export const Locked: Story = { args: { tone: 'neutral', icon: <LockIcon size={12} />, children: 'Locked by Instance' } }

/** A long status name is cut by its place. */
export const LongName: Story = {
  args: { tone: 'waits', children: 'Waiting for somebody in the other team to look at it' },
  decorators: [(Story) => <div style={{ width: 160 }}><Story /></div>],
}
