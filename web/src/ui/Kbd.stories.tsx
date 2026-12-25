import type { Meta, StoryObj } from '@storybook/react-vite'
import { Kbd } from './Kbd'

const meta = { component: Kbd, args: { children: 'C' } } satisfies Meta<typeof Kbd>
export default meta
type Story = StoryObj<typeof meta>

export const Key: Story = {}

export const Combination: Story = { args: { children: '⌘↵' } }
