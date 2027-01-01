import type { Meta, StoryObj } from '@storybook/react-vite'
import { useState } from 'react'
import { expect, userEvent, within } from 'storybook/test'
import { GroupHeader } from './GroupHeader'
import { ProjectTile } from './ProjectTile'
import { StatusIcon } from './StatusIcon'

const meta = {
  component: GroupHeader,
  args: { name: 'In progress', count: 2, open: true, onToggle: () => {} },
  render: function Render(args) {
    const [open, setOpen] = useState(args.open)
    return <GroupHeader {...args} open={open} onToggle={setOpen} />
  },
} satisfies Meta<typeof GroupHeader>
export default meta
type Story = StoryObj<typeof meta>

/** In the list, by status. */
export const InList: Story = { args: { icon: <StatusIcon category="started" label={null} /> } }

/** On Today, a project with its key prefix and a note. */
export const OnToday: Story = { args: { icon: <ProjectTile projectId="p1" size={18} />, name: 'Frontend', code: 'FEN', note: '1 overdue' } }

export const Folded: Story = { args: { ...InList.args, open: false } }

/** Nothing is below it. */
export const Empty: Story = { args: { ...InList.args, count: 0, empty: true } }

export const LongName: Story = { args: { ...OnToday.args, name: 'Everything about the first load of the web app and the pages people open first, in every browser' } }

/** ← folds it and → opens it again. */
export const Keyboard: Story = {
  args: InList.args,
  play: async ({ canvasElement }) => {
    const button = within(canvasElement).getByRole('button')
    button.focus()
    await userEvent.keyboard('{ArrowLeft}')
    await expect(button).toHaveAttribute('aria-expanded', 'false')
    await userEvent.keyboard('{ArrowRight}')
    await expect(button).toHaveAttribute('aria-expanded', 'true')
  },
}
