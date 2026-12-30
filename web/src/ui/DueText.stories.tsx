import type { Meta, StoryObj } from '@storybook/react-vite'
import { DueText } from './DueText'

const meta = { component: DueText, args: { date: '2026-11-25', late: false, today: '2026-11-25' } } satisfies Meta<typeof DueText>
export default meta
type Story = StoryObj<typeof meta>

export const Today: Story = {}

export const Later: Story = { args: { date: '2026-12-31' } }

/** In danger, and relative. */
export const Overdue: Story = { args: { date: '2026-11-23', late: true } }
