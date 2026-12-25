import type { Meta, StoryObj } from '@storybook/react-vite'
import { fn } from 'storybook/test'
import { signedIn, themeOf } from '../../.storybook/decorators'
import { setThemeChoice } from './theme'
import { AccountSwitch, AppearanceBinding, ThemeOptions, ThemeSwitch } from './ThemeSwitch'

const meta = {
  component: ThemeOptions,
  subcomponents: { ThemeSwitch, AccountSwitch, AppearanceBinding },
  args: { choice: 'system', pick: fn() },
} satisfies Meta<typeof ThemeOptions>
export default meta
type Story = StoryObj<typeof meta>

export const Light: Story = { args: { choice: 'light' } }
export const Dark: Story = { args: { choice: 'dark' } }
export const System: Story = {}

/** On the sign-in screen: this browser remembers the choice, and the page changes with it. */
export const SignIn: Story = {
  render: (_, context) => {
    const theme = themeOf(context)
    // Stored before the switch reads it, so it starts on the toolbar's theme.
    setThemeChoice(theme)
    return <ThemeSwitch key={theme} />
  },
}

/** For a signed-in user: the server remembers the choice. */
export const Account: Story = {
  render: () => (
    <>
      <AppearanceBinding />
      <AccountSwitch />
    </>
  ),
  decorators: [signedIn()],
}
