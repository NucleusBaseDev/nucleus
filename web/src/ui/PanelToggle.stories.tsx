import type { Meta, StoryObj } from '@storybook/react-vite'
import { fn } from 'storybook/test'
import { signedIn } from '../../.storybook/decorators'
import { PanelToggle } from './PanelToggle'

const meta = {
  component: PanelToggle,
  decorators: [signedIn()],
  args: { side: 'left', shown: true, onToggle: fn() },
} satisfies Meta<typeof PanelToggle>
export default meta
type Story = StoryObj<typeof meta>

export const NavigationShown: Story = {}

export const NavigationHidden: Story = { args: { shown: false } }

export const SidePanelShown: Story = { args: { side: 'right' } }

export const SidePanelHidden: Story = { args: { side: 'right', shown: false } }

/** In a panel over the content, which it hides. */
export const InThePanel: Story = { args: { side: 'right', within: true } }

/** Out of sight while the one in the panel stands for it. */
export const Moved: Story = { args: { side: 'right', moved: true } }
