import type { Meta, StoryObj } from '@storybook/react-vite'
import { LabelChip } from './LabelChip'

const label = { id: 'l1', projectId: 'p1', name: 'Today', color: 'rose' as const }
const meta = { component: LabelChip, args: { label } } satisfies Meta<typeof LabelChip>
export default meta
type Story = StoryObj<typeof meta>

export const Label: Story = {}

/** A long name is cut. */
export const LongName: Story = { args: { label: { ...label, name: 'Everything about the first load of the app' } } }
