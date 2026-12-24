import type { Meta, StoryObj } from '@storybook/react-vite'
import { PriorityIcon } from './PriorityIcon'

const meta = { component: PriorityIcon, args: { size: 32 } } satisfies Meta<typeof PriorityIcon>
export default meta
type Story = StoryObj<typeof meta>

export const None: Story = { args: { priority: 'none', label: 'No priority' } }
export const Low: Story = { args: { priority: 'low', label: 'Low' } }
export const Medium: Story = { args: { priority: 'medium', label: 'Medium' } }
export const High: Story = { args: { priority: 'high', label: 'High' } }
export const Urgent: Story = { args: { priority: 'urgent', label: 'Urgent' } }
