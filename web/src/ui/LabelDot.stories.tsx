import type { Meta, StoryObj } from '@storybook/react-vite'
import { LABEL_COLORS } from '../data/client'
import { LabelDot } from './LabelDot'

const meta = { component: LabelDot, args: { color: 'jade' } } satisfies Meta<typeof LabelDot>
export default meta
type Story = StoryObj<typeof meta>

export const Decorative: Story = {}

/** Says its colour to a screen reader. */
export const Named: Story = { args: { named: true } }

export const Colors: Story = {
  render: () => (
    <div style={{ display: 'flex', gap: 8 }}>
      {LABEL_COLORS.map((c) => <LabelDot key={c} color={c} />)}
    </div>
  ),
}
