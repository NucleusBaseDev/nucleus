import type { Meta, StoryObj } from '@storybook/react-vite'
import { StatusIcon } from './StatusIcon'

const meta = { component: StatusIcon, args: { size: 32 } } satisfies Meta<typeof StatusIcon>
export default meta
type Story = StoryObj<typeof meta>

export const Backlog: Story = { args: { category: 'backlog', label: 'Backlog' } }
export const Unstarted: Story = { args: { category: 'unstarted', label: 'To do' } }
export const Started: Story = { args: { category: 'started', label: 'In progress' } }
/** A started status after the project's first. */
export const Later: Story = { args: { category: 'started', shape: 'later', label: 'Review' } }
/** A status whose "Waits for a person" switch is on. */
export const Waits: Story = { args: { category: 'started', shape: 'waits', label: 'To check' } }
export const Done: Story = { args: { category: 'done', label: 'Done' } }
