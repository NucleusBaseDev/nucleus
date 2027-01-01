import type { Meta, StoryObj } from '@storybook/react-vite'
import { expect, within } from 'storybook/test'
import { framedInDocs, signedIn } from '../../.storybook/decorators'
import type { LabelJSON, StatusJSON } from '../data/client'
import { IconButton } from './Button'
import { IssueLine, type IssueLineProps } from './IssueLine'
import { MoreIcon } from './icons'
import rows from './rows.module.css'

const status = (id: string, name: string, category: StatusJSON['category'], waitsForPerson = false): StatusJSON => ({ id, name, category, waitsForPerson, rank: id, projectId: 'p1' })
const statuses = [status('a', 'Backlog', 'backlog'), status('b', 'Todo', 'unstarted'), status('c', 'In progress', 'started'), status('d', 'Review', 'started'), status('e', 'To check', 'started', true), status('f', 'Done', 'done')]
const label = (name: string, color: LabelJSON['color']): LabelJSON => ({ id: name, projectId: 'p1', name, color })
const reader = { id: 'someone', name: 'reader' }
const LONG = 'Everything about the first load of the web app and the pages people open first, in every browser we support today'

const meta = {
  component: IssueLine,
  decorators: [
    (Story) => (
      <ul className={rows.rows}>
        <li className={rows.row}>
          <Story />
        </li>
      </ul>
    ),
    signedIn(),
  ],
  args: {
    issueKey: 'FEN-318',
    title: 'Keep long titles one colour',
    status: statuses[1],
    statuses,
    open: (main) => <a {...main} href="#issue" />,
  },
} satisfies Meta<typeof IssueLine>
export default meta
type Story = StoryObj<typeof meta>

const all = {
  type: 'Bug', labels: [label('Today', 'rose')], priority: 'medium', due: { date: '2027-01-01', late: false, today: '2027-01-01' }, assignee: reader, onStatus: () => {},
} satisfies Partial<IssueLineProps>

/** In the list: every part, and the button of its menu. */
export const InList: Story = {
  args: { ...all, tail: <IconButton size="small" aria-label="Actions for FEN-318"><MoreIcon size={15} /></IconButton> },
  play: async ({ canvasElement }) => {
    // The order is the same everywhere (FEN-310).
    await expect(within(canvasElement).getByRole('link')).toHaveTextContent(/^FEN-318Keep long titles one colourBugTodayDue Today.*Assigned to reader$/)
  },
}

/** On Today: overdue. */
export const OnToday: Story = {
  args: { ...all, labels: [], priority: 'high', due: { date: '2026-12-31', late: true, today: '2027-01-01' }, phone: 'wrapped' },
}

/** A place that ends the row with words of its own, as Today does for the work of agents. */
export const OwnEnd: Story = { args: { status: statuses[2], ownEnd: <span>Claude Code, 40 min</span> } }

/** Under its parent's Sub-issues: no one and no due date keep their places. */
export const SubIssue: Story = { args: { priority: 'low', due: null, assignee: null } }

/** Linked from another issue. */
export const LinkedIssue: Story = { args: { status: statuses[4] } }

/** Found by search, in its text. */
export const Found: Story = {
  args: { status: statuses[3], note: <>Store the <mark>board</mark> parts in the corner.</>, ownEnd: <span>Frontend</span>, phone: 'wrapped' },
}

/** Done: the title steps back. */
export const Done: Story = { args: { ...all, status: statuses[5] } }

/** Created here, and not answered by the server yet. */
export const Saving: Story = { args: { issueKey: null, prefix: 'FEN', pending: true, open: undefined } }

/** The server refused it. */
export const Refused: Story = { args: { issueKey: null, prefix: 'FEN', failed: true, open: undefined } }

/** The title keeps its room, and the labels give way. */
export const LongContent: Story = {
  args: { ...all, issueKey: 'PROJECT-12345', title: LONG, type: 'Improvement', labels: [label('Everything about the first load', 'jade'), label('Accessibility', 'sky'), label('Performance', 'amber'), label('Needs a decision', 'red')] },
}

/** One of each status: every one has a shape of its own. */
export const Statuses: Story = {
  parameters: framedInDocs(320),
  render: (args) => (
    <>
      {statuses.map((s) => (
        <IssueLine key={s.id} {...args} title={s.name} status={s} />
      ))}
    </>
  ),
}
