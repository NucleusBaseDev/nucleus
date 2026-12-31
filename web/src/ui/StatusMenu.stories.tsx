import type { Meta, StoryObj } from '@storybook/react-vite'
import { fn } from 'storybook/test'
import { framedInDocs } from '../../.storybook/decorators'
import { StatusMenu } from './StatusMenu'
import button from './button.module.css'

const meta = {
  component: StatusMenu,
  parameters: framedInDocs(300),
  args: {
    statuses: [
      { id: 's1', name: 'Backlog', category: 'backlog', rank: 'a0', projectId: 'p1', waitsForPerson: false },
      { id: 's2', name: 'To do', category: 'unstarted', rank: 'a1', projectId: 'p1', waitsForPerson: false },
      { id: 's3', name: 'In progress', category: 'started', rank: 'a2', projectId: 'p1', waitsForPerson: false },
      { id: 's4', name: 'Done', category: 'done', rank: 'a3', projectId: 'p1', waitsForPerson: false },
    ],
    current: 's3',
    onChoose: fn(),
    triggerProps: { className: button.ghostButton },
    children: 'Status: In progress',
  },
} satisfies Meta<typeof StatusMenu>
export default meta
type Story = StoryObj<typeof meta>

export const Closed: Story = {}

export const Open: Story = { args: { open: true } }
