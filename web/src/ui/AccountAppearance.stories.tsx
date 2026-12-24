import type { Meta, StoryObj } from '@storybook/react-vite'
import { DropdownMenu } from 'radix-ui'
import { fn, screen, userEvent } from 'storybook/test'
import { signedIn } from '../../.storybook/decorators'
import { AccountSheet, AppearanceMenu, RailThemeButton } from './AccountAppearance'
import { AppearanceBinding } from './ThemeSwitch'

const meta = { decorators: [signedIn()] } satisfies Meta
export default meta
type Story = StoryObj<typeof meta>

/** Click it: the page changes with it, as in the app. */
export const RailButton: Story = {
  render: () => (
    <>
      <AppearanceBinding />
      <RailThemeButton />
    </>
  ),
}

const menu = () => (
  <DropdownMenu.Root open modal={false}>
    <DropdownMenu.Trigger className="avatar" aria-label="Account">A</DropdownMenu.Trigger>
    <DropdownMenu.Portal>
      <DropdownMenu.Content className="menu" align="start" sideOffset={4}>
        <DropdownMenu.Label className="menu-label">Preferences</DropdownMenu.Label>
        <AppearanceMenu />
      </DropdownMenu.Content>
    </DropdownMenu.Portal>
  </DropdownMenu.Root>
)

export const Menu: Story = { render: menu }

export const MenuSafeModeOn: Story = {
  render: menu,
  decorators: [signedIn({ appearance: { appearance: 'system', safeMode: true }, singleKeys: { enabled: false } })],
}

export const SheetClosed: Story = { render: () => <AccountSheet /> }

const openSheet = async () => {
  await userEvent.click(screen.getByRole('button', { name: /account settings/ }))
  await screen.findByRole('dialog')
}

export const Sheet: Story = { render: () => <AccountSheet />, play: openSheet }

export const SheetWithEveryGroup: Story = {
  render: () => (
    <AccountSheet
      openPalette={fn()}
      account={<a className="menu-item" href="#password">Password</a>}
      footer={<button type="button" className="menu-item safe-mode menu-signout">Sign out</button>}
    >
      <a className="menu-item" href="#activity">Activity</a>
    </AccountSheet>
  ),
  play: openSheet,
}
