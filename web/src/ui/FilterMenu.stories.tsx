import type { Meta, StoryObj } from '@storybook/react-vite'
import { expect, fn, screen, userEvent } from 'storybook/test'
import { framedInDocs } from '../../.storybook/decorators'
import { FilterMenu } from './FilterMenu'

const meta = {
  component: FilterMenu,
  parameters: framedInDocs(260),
  args: {
    count: 0,
    filters: [
      { key: 'kind', name: 'Item type', options: [{ value: 'page', name: 'Pages' }, { value: 'issue', name: 'Issues' }], chosen: [] },
      { key: 'action', name: 'Action', options: [{ value: 'create', name: 'Created' }], chosen: [] },
    ],
    onToggle: fn(),
    onClear: fn(),
    children: 'Filter',
  },
} satisfies Meta<typeof FilterMenu>
export default meta
type Story = StoryObj<typeof meta>

export const Closed: Story = {}

/** One filter is on: its name has a count, its choice a check, and the menu ends with Clear filters. */
export const Open: Story = {
  args: { count: 1, filters: [{ ...meta.args.filters[0], chosen: ['issue'] }, meta.args.filters[1]] },
  play: async ({ canvas }) => {
    await userEvent.click(canvas.getByRole('button', { name: 'Filter, 1 on' }))
    await userEvent.click(await screen.findByRole('menuitem', { name: /Item type/ }))
    await expect(await screen.findByRole('menuitemcheckbox', { name: 'Issues' })).toBeChecked()
    await expect(screen.getByRole('menuitem', { name: 'Clear filters' })).toBeVisible()
  },
}
