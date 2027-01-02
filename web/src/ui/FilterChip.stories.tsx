import type { Meta, StoryObj } from '@storybook/react-vite'
import { fn } from 'storybook/test'
import { FilterChip } from './FilterChip'

const meta = {
  component: FilterChip,
  args: { label: 'Remove filter: Item type, Issues', name: 'Issues', onRemove: fn() },
} satisfies Meta<typeof FilterChip>
export default meta
type Story = StoryObj<typeof meta>

export const Short: Story = {}

export const LongName: Story = {
  args: { label: 'Remove filter: Folder, Planning / Everything about the first release', name: 'Planning / Everything about the first release' },
}
