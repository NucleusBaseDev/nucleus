import type { Meta, StoryObj } from '@storybook/react-vite'
import { fn } from 'storybook/test'
import { LoadError } from './LoadError'

const meta = { component: LoadError, parameters: { layout: 'fullscreen' }, args: { onRetry: fn() } } satisfies Meta<typeof LoadError>
export default meta

export const Unreachable: StoryObj<typeof meta> = {}
