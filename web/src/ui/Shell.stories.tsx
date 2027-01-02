import type { Meta, StoryObj } from '@storybook/react-vite'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { framedInDocs, signedIn, withRouter } from '../../.storybook/decorators'
import { USER } from '../../.storybook/server'
import { sessionQuery } from '../data/queries'
import { Shell } from './Shell'

const meta = {
  component: Shell,
  parameters: { layout: 'fullscreen', ...framedInDocs(400) },
  decorators: [withRouter],
  argTypes: { palette: { control: false }, children: { control: false } },
  args: { children: <p>The screen’s content</p> },
} satisfies Meta<typeof Shell>
export default meta
type Story = StoryObj<typeof meta>

export const SignedIn: Story = { decorators: [signedIn()] }

export const Root: Story = { decorators: [signedIn({ user: { ...USER, username: 'root', root: true } })] }

export const Wide: Story = { decorators: [signedIn()], args: { wide: true } }

export const ServerUnreachable: Story = { decorators: [signedIn({ healthy: false })] }

export const SignedOut: Story = {
  decorators: [
    (Story) => {
      const qc = new QueryClient()
      qc.setQueryData(sessionQuery.queryKey, { setupRequired: false })
      return (
        <QueryClientProvider client={qc}>
          <Story />
        </QueryClientProvider>
      )
    },
  ],
}
