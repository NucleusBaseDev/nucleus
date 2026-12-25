import type { Meta, StoryObj } from '@storybook/react-vite'
import { DropdownMenu } from 'radix-ui'
import { fn, screen, userEvent } from 'storybook/test'
import { framedInDocs, signedIn } from '../../.storybook/decorators'
import { AccountSheet, AppearanceMenu, RailThemeButton } from './AccountAppearance'
import { AppearanceBinding } from './ThemeSwitch'
import menu from './menu.module.css'
import avatar from './userAvatar.module.css'

const meta = {
  component: AccountSheet,
  subcomponents: { AppearanceMenu, RailThemeButton },
  parameters: framedInDocs(480),
  decorators: [signedIn()],
} satisfies Meta<typeof AccountSheet>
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

const openMenu = () => (
  <DropdownMenu.Root open modal={false}>
    <DropdownMenu.Trigger className={avatar.userAvatar} aria-label="Account">A</DropdownMenu.Trigger>
    <DropdownMenu.Portal>
      <DropdownMenu.Content className={menu.popup} align="start" sideOffset={4}>
        <DropdownMenu.Label className={menu.menuLabel}>Preferences</DropdownMenu.Label>
        <AppearanceMenu />
      </DropdownMenu.Content>
    </DropdownMenu.Portal>
  </DropdownMenu.Root>
)

export const Menu: Story = { render: openMenu }

export const MenuSafeModeOn: Story = {
  render: openMenu,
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
      account={<a className={menu.menuItem} data-focus-ring="inset" href="#password">Password</a>}
      footer={<button type="button" className={`${menu.menuItem} ${menu.menuButton}`} data-focus-ring="inset">Sign out</button>}
    >
      <a className={menu.menuItem} data-focus-ring="inset" href="#activity">Activity</a>
    </AccountSheet>
  ),
  play: openSheet,
}
