import type { Meta, StoryObj } from '@storybook/react-vite'
import { CriteriaMeter } from './CriteriaMeter'

const meta = {
  component: CriteriaMeter,
  args: { done: 3, total: 5 },
  decorators: [(Story) => <div style={{ display: 'flex', width: 220 }}><Story /></div>],
} satisfies Meta<typeof CriteriaMeter>
export default meta
type Story = StoryObj<typeof meta>

export const Some: Story = {}

export const NoneDone: Story = { args: { done: 0 } }

export const AllDone: Story = { args: { done: 5 } }

/** More than 8: the bars show the share that is done. */
export const Many: Story = { args: { done: 12, total: 40 } }
