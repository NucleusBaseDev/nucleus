import type { Meta, StoryObj } from '@storybook/react-vite'
import { AT, signedIn } from '../../.storybook/decorators'
import { logoSetting } from '../../.storybook/server'
import { ContextLogo, HeaderLogo } from './ContextLogo'

const IMAGE = 'app-icon-180.png'

const meta = { component: ContextLogo, subcomponents: { HeaderLogo }, args: { name: 'Workshop' } } satisfies Meta<typeof ContextLogo>
export default meta
type Story = StoryObj<typeof meta>

export const Letter: Story = {}

export const Image: Story = { args: { logo: IMAGE } }

/** An image that doesn't load gives way to the letter. */
export const ImageMissing: Story = { args: { logo: 'gone' } }

/** The logo that the settings name for the open workspace or project. */
export const Header: Story = {
  render: ({ name }) => <HeaderLogo at={AT} name={name} />,
  decorators: [signedIn({ settings: { level: 'workspace', canEdit: true, settings: [logoSetting(IMAGE)] } })],
}

/** Safe mode ignores the image. */
export const HeaderInSafeMode: Story = {
  render: Header.render,
  decorators: [
    signedIn({
      appearance: { appearance: 'dark', safeMode: true },
      settings: { level: 'workspace', canEdit: true, settings: [logoSetting(IMAGE)] },
    }),
  ],
}
