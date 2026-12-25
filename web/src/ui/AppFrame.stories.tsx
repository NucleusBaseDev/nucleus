import type { Meta, StoryObj } from '@storybook/react-vite'
import { screen, userEvent } from 'storybook/test'
import { signedIn, withRouter } from '../../.storybook/decorators'
import { AccountSheet } from './AccountAppearance'
import { AppFrame } from './AppFrame'
import { ContextLogo } from './ContextLogo'
import navItem from './navItem.module.css'
import button from './button.module.css'

const PANEL = 'nucleus.panel.navigation'

const meta = {
  component: AppFrame,
  parameters: { layout: 'fullscreen' },
  decorators: [withRouter, signedIn()],
  beforeEach: () => {
    localStorage.removeItem(PANEL)
    return () => localStorage.removeItem(PANEL)
  },
  args: {
    rail: (
      <div>
        <a className={navItem.navItem} data-focus-ring="inset" href="#destination">A destination</a>
      </div>
    ),
    header: <ContextLogo name="Workshop" />,
    account: <AccountSheet />,
    navigation: ({ openDrawer }) => (
      <button type="button" className={button.ghostButton} onClick={(e) => openDrawer(e.currentTarget)}>
        The app’s tab bar
      </button>
    ),
    children: <p>The screen’s content</p>,
  },
} satisfies Meta<typeof AppFrame>
export default meta
type Story = StoryObj<typeof meta>

export const Desktop: Story = {}

export const NavigationHidden: Story = { beforeEach: () => localStorage.setItem(PANEL, 'hidden') }

export const Phone: Story = { globals: { viewport: { value: 'mobile2' } } }

export const PhoneNavigationOpen: Story = {
  globals: { viewport: { value: 'mobile2' } },
  play: async () => {
    await userEvent.click(screen.getByRole('button', { name: 'Open navigation' }))
    await screen.findByRole('dialog', { name: 'Navigation' })
  },
}
