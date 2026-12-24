import type { Meta, StoryObj } from '@storybook/react-vite'
import { fn } from 'storybook/test'
import { RestoreNote } from './RestoreNote'

const meta = { component: RestoreNote, args: { onDismiss: fn() } } satisfies Meta<typeof RestoreNote>
export default meta
type Story = StoryObj<typeof meta>

export const Restored: Story = { args: { note: { text: 'Restored the version from Monday.' } } }

export const Failed: Story = { args: { note: { text: 'Couldn’t restore this version.', retry: fn() } } }
