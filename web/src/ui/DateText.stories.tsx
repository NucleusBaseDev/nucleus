import type { Meta, StoryObj } from '@storybook/react-vite'
import type { ReactNode } from 'react'
import { DateText } from './DateText'
import { localDayAfter } from './dates'
import { DateTip } from './DateTip'

const meta = {
  component: DateText,
  decorators: [(Story) => <><Story /><DateTip /></>],
} satisfies Meta<typeof DateText>
export default meta
type Story = StoryObj<typeof DateText>

const ago = (ms: number) => Date.now() - ms
const HOUR = 3_600_000
const Lines = ({ children }: { children: ReactNode[] }) => <div>{children.map((line, i) => <p key={i}>{line}</p>)}</div>

/** From "just now" to the date with its year. */
export const Moments: Story = {
  render: () => <Lines>{[0, HOUR / 12, 24 * HOUR, 72 * HOUR, 240 * HOUR, 24 * 400 * HOUR].map((ms) => <DateText key={ms} at={ago(ms)} />)}</Lines>,
}

/** After a word, "yesterday" has no capital. */
export const AfterAWord: Story = { render: () => <p>Updated <DateText at={ago(24 * HOUR)} afterWord /></p> }

/** A state that lasts: since when. */
export const Lasting: Story = {
  render: () => <Lines>{[HOUR / 2, 26 * HOUR, 72 * HOUR, 240 * HOUR].map((ms) => <DateText key={ms} at={ago(ms)} since />)}</Lines>,
}

/** Under a heading that names the day. */
export const Clock: Story = { args: { at: '2026-12-12T14:05:33Z', clock: true } }

/** A calendar date, such as a due date: coming days by their weekday, past ones counted. */
export const Dates: Story = {
  render: () => <Lines>{[0, 1, 3, 20, -1, -3, -400].map((days) => <DateText key={days} date={localDayAfter(days)} />)}</Lines>,
}

/** A record of what happened: the audit log and version history. */
export const Exact: Story = { args: { at: '2026-12-12T14:05:33Z', exact: true } }

export const ExactDate: Story = { args: { date: '2026-12-31', exact: true } }

/** The day a screen is about. The keyboard stops at it. */
export const Heading: Story = { args: { date: '2026-11-25', heading: true, note: '(UTC)', tabStop: true } }
