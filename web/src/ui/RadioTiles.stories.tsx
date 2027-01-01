import type { Meta, StoryObj } from '@storybook/react-vite'
import { useState } from 'react'
import { expect, fn, screen, userEvent } from 'storybook/test'
import { CheckIcon, MoonIcon, SunIcon } from './icons'
import { LabelDot } from './LabelDot'
import menu from './menu.module.css'
import { RadioTiles } from './RadioTiles'

const THEMES = [{ value: 'light', label: 'Light', Icon: SunIcon }, { value: 'dark', label: 'Dark', Icon: MoonIcon }]

const meta = {
  component: RadioTiles,
  args: { label: 'Appearance', value: 'light', tiles: [], onChange: fn() },
  render: function Chosen(args) {
    const [value, setValue] = useState(args.value)
    return (
      <div style={{ maxWidth: 260 }}>
        <RadioTiles {...args} tileClassName={menu.menuItem} value={value} onChange={setValue}
          tiles={THEMES.map(({ value: v, label, Icon }) => ({ value: v, content: <><Icon size={16} /> {label}{v === value && <span className={menu.choiceCheck}><CheckIcon size={16} /></span>}</> }))} />
      </div>
    )
  },
} satisfies Meta<typeof RadioTiles<string>>
export default meta
type Story = StoryObj<typeof meta>

/** Rows of a sheet. The place draws the tiles, and what the chosen one shows. */
export const Rows: Story = {}

/** One tab stop; the arrow keys move the choice. */
export const Focused: Story = {
  play: async () => {
    await userEvent.tab()
    await userEvent.keyboard('{ArrowDown}')
    await expect(screen.getByRole('radio', { name: 'Dark' })).toBeChecked()
  },
}

/** Tiles without words have a name. */
export const Colors: Story = {
  render: (args) => (
    <RadioTiles {...args} label="Label color" value="jade" tiles={[{ value: 'jade', name: 'Jade', content: <LabelDot color="jade" /> }, { value: 'red', name: 'Red', content: <LabelDot color="red" /> }]} />
  ),
  play: async () => expect(screen.getByRole('radio', { name: 'Jade' })).toBeChecked(),
}

export const Busy: Story = { args: { busy: true } }
