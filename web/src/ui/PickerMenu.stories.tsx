import type { Meta, StoryObj } from '@storybook/react-vite'
import { fn } from 'storybook/test'
import { framedInDocs } from '../../.storybook/decorators'
import { PickerMenu } from './PickerMenu'
import { PriorityIcon } from './PriorityIcon'
import button from './button.module.css'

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
    triggerProps: { className: button.ghostButton },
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
