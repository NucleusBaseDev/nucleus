import type { Meta, StoryObj } from '@storybook/react-vite'
import { expect, fn, screen, userEvent } from 'storybook/test'
import { framedInDocs } from '../../.storybook/decorators'
import { StatusMenu } from './StatusMenu'
import { buttonLook } from './buttonLook'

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
    triggerProps: { className: buttonLook() },
    children: 'Status: In progress',
  },
} satisfies Meta<typeof StatusMenu>
export default meta
type Story = StoryObj<typeof meta>

export const Closed: Story = {}

export const Open: Story = { args: { open: true } }

/** A number chooses its status, also past the current one, which shows its check. */
export const ChosenByNumber: Story = {
  args: { open: true },
  play: async ({ args }) => {
    await screen.findByRole('menuitemradio', { name: 'Done' })
    await userEvent.keyboard('4')
    await expect(args.onChoose).toHaveBeenCalledWith(args.statuses[3])
  },
}

/** Statuses after the ninth have no number. */
export const MoreThanNine: Story = {
  parameters: framedInDocs(460),
  args: {
    open: true,
    statuses: Array.from({ length: 11 }, (_, i) => ({ id: `n${i}`, name: `Stage ${i + 1}`, category: 'started' as const, rank: `a${String(i).padStart(2, '0')}`, projectId: 'p1', waitsForPerson: i === 10 })),
    current: 'n1',
    children: 'Status: Stage 2',
  },
}
