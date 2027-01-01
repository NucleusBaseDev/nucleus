import type { Meta, StoryObj } from '@storybook/react-vite'
import { useState } from 'react'
import { expect, fn, screen, userEvent } from 'storybook/test'
import field from './field.module.css'
import { Slider } from './Slider'

const meta = {
  component: Slider,
  args: { label: 'Corner radius', value: 24, max: 32, onChange: fn() },
  render: function Moved(args) {
    const [value, setValue] = useState(args.value)
    return (
      <div style={{ maxWidth: 260 }}>
        <div className={field.fieldLabel}>Corner radius · {value}px</div>
        <Slider {...args} value={value} valueText={`${value}px`} onChange={setValue} />
      </div>
    )
  },
} satisfies Meta<typeof Slider>
export default meta
type Story = StoryObj<typeof meta>

export const Filled: Story = {}

export const AtItsStart: Story = { args: { value: 0 } }

export const AtItsEnd: Story = { args: { value: 32 } }

export const Focused: Story = {
  play: async () => {
    await userEvent.tab()
    await userEvent.keyboard('{ArrowRight}')
    const slider = screen.getByRole('slider', { name: 'Corner radius' })
    await expect(slider).toHaveFocus()
    await expect(slider).toHaveAttribute('aria-valuetext', '25px')
  },
}

export const Disabled: Story = { args: { disabled: true } }
export const Busy: Story = { args: { busy: true } }
