import type { Meta, StoryObj } from '@storybook/react-vite'
import { expect } from 'storybook/test'
import { Claim } from './Claim'

const ago = (minutes: number) => new Date(Date.now() - minutes * 60_000).toISOString()

const meta = {
  component: Claim,
  args: { holder: 'Claude Code', claimedAt: ago(40.5), lastWriteAt: ago(5) },
  decorators: [(Story) => <div style={{ display: 'flex', width: 220 }}><Story /></div>],
} satisfies Meta<typeof Claim>
export default meta
type Story = StoryObj<typeof meta>

export const Working: Story = {}

/** The name is shortened, never the time. */
export const LongName: Story = {
  args: { holder: 'Claude Code on a computer with a long name' },
  play: async ({ canvas }) => {
    const [name, claim] = [canvas.getByTestId('claim-holder'), canvas.getByTestId('claim')]
    await expect(name.scrollWidth).toBeGreaterThan(name.clientWidth)
    await expect(claim.scrollWidth).toBe(claim.clientWidth)
  },
}

/** Nothing written for 12 hours. The time counts from the last change, not from the claim. */
export const Quiet: Story = { args: { claimedAt: ago(40 * 60), lastWriteAt: ago(26 * 60 + 1) } }

export const QuietForDays: Story = { args: { claimedAt: ago(99 * 60), lastWriteAt: ago(75 * 60) } }
