import type { Meta, StoryObj } from '@storybook/react-vite'
import { expect, fn, screen } from 'storybook/test'
import { framedInDocs } from '../../.storybook/decorators'
import { PickerMenu } from './PickerMenu'
import { PriorityIcon } from './PriorityIcon'
import { buttonLook } from './buttonLook'

const meta = {
  component: PickerMenu,
  parameters: framedInDocs(260),
  args: {
    label: 'Priority',
    testId: 'priority-menu',
    current: 'medium',
    options: [
      { value: 'high', name: 'High', icon: <PriorityIcon priority="high" label={null} /> },
      { value: 'medium', name: 'Medium', icon: <PriorityIcon priority="medium" label={null} /> },
      { value: 'low', name: 'Low', icon: <PriorityIcon priority="low" label={null} /> },
    ],
    onChoose: fn(),
    triggerProps: { className: buttonLook() },
    children: 'Priority: Medium',
  },
} satisfies Meta<typeof PickerMenu>
export default meta
type Story = StoryObj<typeof meta>

export const Closed: Story = {}

export const Open: Story = { args: { open: true } }

/** Options under headings, each with its key. */
export const Grouped: Story = {
  args: {
    open: true,
    label: 'Project',
    current: 'bld',
    options: [
      { value: 'bld', name: 'Build', detail: 'BLD', group: 'Nucleus', groupId: 'n' },
      { value: 'doc', name: 'Documentation', detail: 'DOC', group: 'Nucleus', groupId: 'n' },
      { value: 'hom', name: 'Home', detail: 'HOM', group: 'Personal', groupId: 'p' },
    ],
    children: 'Project: Build',
  },
}

export const WithoutIcons: Story = {
  args: {
    open: true,
    label: 'Type',
    current: 'bug',
    options: [{ value: 'task', name: 'Task' }, { value: 'bug', name: 'Bug' }],
    children: 'Type: Bug',
  },
}

/** On the phone: at the foot of the screen, from edge to edge. */
export const Sheet: Story = {
  args: { open: true, sheet: true },
  globals: { viewport: { value: 'mobile2' } },
  play: async () => {
    const sheet = (await screen.findByRole('menu')).getBoundingClientRect()
    await expect([sheet.left, Math.round(sheet.bottom), Math.round(sheet.width)]).toEqual([0, window.innerHeight, window.innerWidth])
    for (const row of screen.getAllByRole('menuitemradio')) await expect(row.getBoundingClientRect().height).toBeGreaterThanOrEqual(48)
  },
}
