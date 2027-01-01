import type { Meta, StoryObj } from '@storybook/react-vite'
import { fn } from 'storybook/test'
import { framedInDocs } from '../../.storybook/decorators'
import { BottomSheet } from './BottomSheet'
import { Button } from './Button'

const meta = {
  component: BottomSheet,
  args: { title: 'Change the order', onClose: fn(), returnFocus: fn(), children: <><p>Newest first</p><Button>Cancel</Button></> },
  parameters: framedInDocs(320),
} satisfies Meta<typeof BottomSheet>
export default meta
type Story = StoryObj<typeof meta>

export const Open: Story = {}
