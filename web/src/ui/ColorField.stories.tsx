import type { Meta, StoryObj } from '@storybook/react-vite'
import { useState } from 'react'
import { expect, fn, screen, userEvent } from 'storybook/test'
import { ColorField } from './ColorField'
import field from './field.module.css'

const meta = {
  component: ColorField,
  args: { id: 'accent', label: 'Light accent', value: '#0e9f8c', onChange: fn() },
  render: function Chosen(args) {
    const [value, setValue] = useState(args.value)
    return (
      <div style={{ maxWidth: 260 }}>
        <label className={field.fieldLabel} htmlFor="accent">Accent</label>
        <ColorField {...args} value={value} onChange={setValue} />
      </div>
    )
  },
} satisfies Meta<typeof ColorField>
export default meta
type Story = StoryObj<typeof meta>

export const Filled: Story = {}

/** As light as the page: its edge still shows. */
export const White: Story = { args: { value: '#ffffff' } }

/** Three digits are written out when the field is left. */
export const Typed: Story = {
  play: async () => {
    const hex = screen.getByRole('textbox', { name: 'Light accent' })
    await userEvent.clear(hex)
    await userEvent.type(hex, '#36c')
    await userEvent.tab()
    await expect(hex).toHaveValue('#3366CC')
    await expect(screen.getByLabelText('Light accent: choose a color')).toHaveValue('#3366cc')
  },
}

export const Invalid: Story = {
  play: async () => {
    const hex = screen.getByRole('textbox', { name: 'Light accent' })
    await userEvent.clear(hex)
    await userEvent.type(hex, 'teal')
    await userEvent.tab()
    await expect(hex).toHaveAccessibleDescription(/Use a hex color/)
  },
}

export const Disabled: Story = { args: { disabled: true } }
export const Busy: Story = { args: { busy: true } }
export const Phone: Story = { globals: { viewport: { value: 'mobile2' } } }
