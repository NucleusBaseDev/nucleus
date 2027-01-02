import type { Meta, StoryObj } from '@storybook/react-vite'
import { signedIn } from '../../.storybook/decorators'
import { RailThemeButton } from './AccountAppearance'
import { AppearanceBinding } from './ThemeSwitch'

const meta = {
  component: RailThemeButton,
  decorators: [signedIn()],
} satisfies Meta<typeof RailThemeButton>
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
