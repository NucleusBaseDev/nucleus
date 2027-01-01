import type { Meta, StoryObj } from '@storybook/react-vite'
import { useState } from 'react'
import { expect, userEvent, within } from 'storybook/test'
import { MenuIcon, MoonIcon, SunIcon, TrackIcon } from './icons'
import { Segmented } from './Segmented'

const VIEWS = [
  { value: 'board', label: 'Board', icon: <TrackIcon size={14} /> },
  { value: 'list', label: 'List', icon: <MenuIcon size={14} /> },
]

const meta = {
  component: Segmented,
  args: { label: 'Show issues as', value: 'board', segments: VIEWS, onChange: () => {} },
  render: function Chosen(args) {
    const [value, setValue] = useState(args.value)
    return <Segmented {...args} value={value} onChange={setValue} />
  },
} satisfies Meta<typeof Segmented>
export default meta
type Story = StoryObj<typeof meta>

/** One tab stop; the arrow keys move the choice, from the last to the first. */
export const Words: Story = {
  play: async ({ canvasElement }) => {
    const { getByRole } = within(canvasElement)
    await userEvent.click(getByRole('radio', { name: 'List' }))
    await expect(getByRole('radio', { name: 'List' })).toBeChecked()
    await userEvent.keyboard('{ArrowRight}')
    await expect(getByRole('radio', { name: 'Board' })).toBeChecked()
    await expect(getByRole('radio', { name: 'Board' })).toHaveFocus()
    // The browser's Back, not ours.
    await userEvent.keyboard('{Alt>}{ArrowLeft}{/Alt}')
    await expect(getByRole('radio', { name: 'Board' })).toBeChecked()
  },
}

export const Glyphs: Story = {
  args: { label: 'Theme', value: 'light', glyphs: true, segments: [{ value: 'light', label: 'Light', icon: <SunIcon size={15} /> }, { value: 'dark', label: 'Dark', icon: <MoonIcon size={15} /> }] },
}
