import type { Meta, StoryObj } from '@storybook/react-vite'
import { IssueKey } from './IssueKey'

const meta = { component: IssueKey, args: { issueKey: 'DSG-12' } } satisfies Meta<typeof IssueKey>
export default meta
type Story = StoryObj<typeof meta>

export const Key: Story = {}

/** A new issue the server hasn't numbered yet. */
export const Saving: Story = { args: { issueKey: undefined, prefix: 'DSG' } }
