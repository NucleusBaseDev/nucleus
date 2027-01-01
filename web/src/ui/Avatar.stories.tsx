import type { Meta, StoryObj } from '@storybook/react-vite'
import { signedIn } from '../../.storybook/decorators'
import { USER } from '../../.storybook/server'
import { Avatar } from './Avatar'

const meta = { component: Avatar, decorators: [signedIn()], args: { name: 'reader', userId: 'someone' } } satisfies Meta<typeof Avatar>
export default meta
type Story = StoryObj<typeof meta>

/** Someone else: a colour fixed by their user id. */
export const Person: Story = {}

/** The signed-in user. */
export const Yourself: Story = { args: { name: USER.username, userId: USER.id } }

/** Their account is deactivated; pointing at it shows the name. */
export const Deactivated: Story = { args: { name: 'reader (deactivated)', deactivated: true } }

/** No one. */
export const Unassigned: Story = { args: { name: '', userId: '' } }
