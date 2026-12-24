import type { Meta, StoryObj } from '@storybook/react-vite'
import { BrandedLoader } from './BrandedLoader'

const meta = { component: BrandedLoader } satisfies Meta<typeof BrandedLoader>
export default meta
type Story = StoryObj<typeof meta>

export const Centered: Story = { parameters: { layout: 'fullscreen' } }

export const Inline: Story = { args: { inline: true } }
