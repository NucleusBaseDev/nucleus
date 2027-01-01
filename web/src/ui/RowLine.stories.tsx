import type { Meta, StoryObj } from '@storybook/react-vite'
import { PageIcon } from './icons'
import { RowLine } from './RowLine'

const meta = {
  component: RowLine,
  args: { icon: <PageIcon size={15} />, mark: 'Page', title: 'Build order', open: (main) => <a {...main} href="#page" /> },
} satisfies Meta<typeof RowLine>
export default meta
type Story = StoryObj<typeof meta>

/** A page that changed, on Today. */
export const Page: Story = { args: { ownEnd: <span>Claude changed 2 sections</span> } }

/** A page that search found. */
export const Found: Story = {
  args: { title: 'Issue standard', note: <>Move the card on the <mark>board</mark> when the work starts</>, ownEnd: <span>AI Orchestration</span>, phone: 'wrapped' },
}

export const LongContent: Story = {
  args: {
    title: 'Everything about the first load of the web app and the pages people open first, in every browser we support today',
    ownEnd: <span>Claude did 6 things in the last three hours of the day, last: moved it to another folder of the knowledge base</span>,
  },
}
