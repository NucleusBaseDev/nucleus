import type { Meta, StoryObj } from '@storybook/react-vite'
import { useState } from 'react'
import { expect, fn, screen, userEvent } from 'storybook/test'
import { Switch, SwitchTrack } from './Switch'
import menu from './menu.module.css'

const meta = {
  component: Switch,
  subcomponents: { SwitchTrack },
  args: { checked: false, onChange: fn(), children: 'All workspaces' },
  render: function Turned(args) {
    const [checked, setChecked] = useState(args.checked)
    return <Switch {...args} checked={checked} onChange={setChecked} />
  },
} satisfies Meta<typeof Switch>
export default meta
type Story = StoryObj<typeof meta>

export const Off: Story = {}
export const On: Story = { args: { checked: true } }

export const Focused: Story = {
  play: async () => {
    await userEvent.tab()
    await userEvent.keyboard(' ')
    await expect(screen.getByRole('switch', { name: 'All workspaces' })).toBeChecked()
  },
}

/** Its name stands elsewhere, as in a row of Settings. */
export const WithoutWords: Story = { args: { children: undefined, 'aria-label': 'Knowledge' } }

export const LockedOff: Story = { args: { locked: true } }
export const LockedOn: Story = { args: { locked: true, checked: true } }
export const Busy: Story = { args: { busy: true, checked: true } }

/** The whole row is the switch; only the drawing is used. */
export const InARow: Story = {
  render: () => (
    <div style={{ width: 260 }}>
      <button type="button" role="switch" aria-checked="true" className={`${menu.menuItem} ${menu.menuButton}`}>
        <span style={{ flex: 1 }}>Safe mode</span>
        <SwitchTrack />
      </button>
    </div>
  ),
}
