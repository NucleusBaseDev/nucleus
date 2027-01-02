import type { Meta, StoryObj } from '@storybook/react-vite'
import { expect, screen, within } from 'storybook/test'
import { framedInDocs, signedIn, withRouter } from '../../.storybook/decorators'
import { AppFrame } from './AppFrame'
import { AreaHeading } from './AreaHeading'
import { Button } from './Button'
import { ScreenHeader } from './ScreenHeader'
import { TopBarContext } from './topBar'

/** In the frame, under the name of its area. */
const meta = {
  component: AreaHeading,
  parameters: { layout: 'fullscreen', ...framedInDocs(260) },
  decorators: [withRouter, signedIn()],
  argTypes: { children: { control: false }, headingRef: { control: false } },
  args: { title: 'Statuses and types' },
  render: (args) => (
    <AppFrame rail={null} account={null} navigation={() => null}>
      <ScreenHeader title="Settings" tile={false} area />
      <TopBarContext.Provider value={null}><AreaHeading {...args} /></TopBarContext.Provider>
      <p>The screen’s content</p>
    </AppFrame>
  ),
} satisfies Meta<typeof AreaHeading>
export default meta
type Story = StoryObj<typeof meta>

export const InTheContent: Story = {}

export const WithButton: Story = { args: { title: 'Users', children: <Button kind="main">Add user</Button> } }

const inHeader = async () => {
  await expect(await within(screen.getByTestId('phone-header')).findByRole('heading', { level: 1 })).toBeVisible()
}

export const Phone: Story = { globals: { viewport: { value: 'mobile2' } }, play: inHeader }

/** The area's own first screen. */
export const PhoneFirst: Story = { args: { title: 'Settings', first: true }, globals: { viewport: { value: 'mobile2' } }, play: inHeader }
