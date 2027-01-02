import type { Meta, StoryObj } from '@storybook/react-vite'
import { expect, fn, screen } from 'storybook/test'
import { framedInDocs } from '../../.storybook/decorators'
import { BottomSheet, SheetRow } from './BottomSheet'
import { Button } from './Button'
import { IssueIcon, PageIcon } from './icons'

const meta = {
  component: BottomSheet,
  subcomponents: { SheetRow },
  argTypes: { children: { control: false } },
  args: { title: 'Change the order', onClose: fn(), returnFocus: fn(), children: <><p>Newest first</p><Button>Cancel</Button></> },
  parameters: framedInDocs(320),
} satisfies Meta<typeof BottomSheet>
export default meta
type Story = StoryObj<typeof meta>

export const Open: Story = {}

/** Its title is in sight, with Close beside it, and has the focus. */
export const Titled: Story = {
  args: { title: 'Filter', titled: true, children: <p>What to show</p> },
  play: async () => {
    await expect(screen.getByRole('heading', { name: 'Filter' })).toHaveFocus()
  },
}

/** What + in the phone's tab bar opens. A long place is shortened; the name isn't. */
export const Rows: Story = {
  globals: { viewport: { value: 'mobile2' } },
  args: {
    title: 'New',
    children: (
      <>
        <SheetRow icon={<IssueIcon size={20} />} name="New issue" detail="in Frontend" onClick={fn()} />
        <SheetRow icon={<PageIcon size={20} />} name="New page" detail="in The notes that we keep about everything we ever decided" onClick={fn()} />
      </>
    ),
  },
  play: async () => {
    for (const row of screen.getAllByRole('button')) {
      await expect(row.getBoundingClientRect().height).toBeGreaterThanOrEqual(48)
      await expect(row.scrollWidth).toBeLessThanOrEqual(row.clientWidth)
    }
  },
}
