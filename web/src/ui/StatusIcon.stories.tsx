import type { Meta, StoryObj } from '@storybook/react-vite'
import { StatusIcon } from './StatusIcon'

const meta = { component: StatusIcon, args: { size: 32 } } satisfies Meta<typeof StatusIcon>
export default meta
type Story = StoryObj<typeof meta>

export const Backlog: Story = { args: { category: 'backlog', label: 'Backlog' } }
export const Unstarted: Story = { args: { category: 'unstarted', label: 'To do' } }
export const Started: Story = { args: { category: 'started', label: 'In progress' } }
export const Done: Story = { args: { category: 'done', label: 'Done' } }
