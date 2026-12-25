import type { Meta, StoryObj } from '@storybook/react-vite'
import { Lockup, LoginWordmark, Logo } from './Logo'

const meta = { component: Logo, subcomponents: { Lockup, LoginWordmark } } satisfies Meta<typeof Logo>
export default meta
type Story = StoryObj<typeof meta>

export const Mark: Story = { args: { size: 48, label: 'Nucleus' } }

export const LockupStandard: Story = { render: () => <Lockup /> }

export const LockupLogin: Story = { render: () => <Lockup size={30} variant="login" /> }

export const LockupLoader: Story = { render: () => <Lockup size={36} variant="loader" /> }

/** Decorative: it is as wide as its container. */
export const Wordmark: Story = {
  render: () => (
    <div style={{ maxWidth: 480 }}>
      <LoginWordmark />
    </div>
  ),
}
