import type { Meta, StoryObj } from '@storybook/react-vite'
import { ChangeLines } from './ChangeLines'
import { DateText } from './DateText'

const line = (words: string, minutes: number) => ({ key: words, words, end: <DateText at={Date.now() - minutes * 60_000} /> })

const meta = {
  component: ChangeLines,
  args: {
    id: 'changes',
    lines: [line('moved it from Todo to In progress', 42.5), line('raised the priority from Low to Medium', 41.5), line('set the due date to 31 Dec 2026', 40.5)],
  },
} satisfies Meta<typeof ChangeLines>
export default meta
type Story = StoryObj<typeof meta>

export const Lines: Story = {}

/** A long name is whole here, on as many lines as it takes. */
export const LongName: Story = {
  args: { lines: [line(`renamed it from “${'Let the desktop board use the full width of a very wide window '.repeat(4).trim()}”`, 5.5)] },
}
