import type { Meta, StoryObj } from '@storybook/react-vite'
import { fn, screen, userEvent } from 'storybook/test'
import { framedInDocs, signedIn } from '../../.storybook/decorators'
import { AccountSheet, RailThemeButton } from './AccountAppearance'
import { AppearanceBinding } from './ThemeSwitch'
import menu from './menu.module.css'

const meta = {
  component: AccountSheet,
  subcomponents: { RailThemeButton },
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

export const SheetClosed: Story = { render: () => <AccountSheet /> }

const openSheet = async () => {
  await userEvent.click(screen.getByRole('button', { name: /account menu/ }))
  await screen.findByRole('dialog')
}

export const Sheet: Story = { render: () => <AccountSheet />, play: openSheet }

export const SheetWithEverything: Story = {
  render: () => (
    <AccountSheet
      openPalette={fn()}
      footer={<button type="button" className={`${menu.menuItem} ${menu.menuButton}`} data-focus-ring="inset">Sign out</button>}
    >
      <a className={menu.menuItem} data-focus-ring="inset" href="#activity">Activity</a>
    </AccountSheet>
  ),
  play: openSheet,
}
