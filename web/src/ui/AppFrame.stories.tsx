import type { Meta, StoryObj } from '@storybook/react-vite'
import { expect, fn, screen, userEvent } from 'storybook/test'
import { framedInDocs, signedIn, withRouter } from '../../.storybook/decorators'
import { Button } from './Button'
import { AccountSheet } from './AccountAppearance'
import { AppFrame } from './AppFrame'
import { ContextLogo } from './ContextLogo'
import { dismissMessage, showMessage } from './showMessage'
import navItem from './navItem.module.css'

const PANEL = 'nucleus.panel.navigation'

const meta = {
  component: AppFrame,
  parameters: { layout: 'fullscreen', ...framedInDocs(400) },
  decorators: [withRouter, signedIn()],
  beforeEach: () => {
    localStorage.removeItem(PANEL)
    return () => localStorage.removeItem(PANEL)
  },
  // Elements have no useful control.
  argTypes: { rail: { control: false }, header: { control: false }, account: { control: false }, navigation: { control: false }, children: { control: false } },
  args: {
    rail: (
      <div>
        <a className={navItem.navItem} data-focus-ring="inset" href="#destination">A destination</a>
      </div>
    ),
    header: <ContextLogo name="Workshop" />,
    account: <AccountSheet />,
    navigation: ({ openDrawer }) => (
      <Button onClick={(e) => openDrawer(e.currentTarget)}>
        The app’s tab bar
      </Button>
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

const said = () => {
  showMessage({ text: 'FEN-260 moved to Review', action: { label: 'Undo', undoes: true, run: fn() } })
  return dismissMessage
}

/** At the bottom centre of the content box. */
export const Message: Story = {
  beforeEach: said,
  play: async () => {
    const bar = screen.getByTestId('message').getBoundingClientRect()
    const box = screen.getByRole('main').getBoundingClientRect()
    await expect(Math.abs(bar.left + bar.right - box.left - box.right)).toBeLessThanOrEqual(2)
    await expect(bar.bottom).toBeLessThan(box.bottom)
  },
}

/** The end of a long screen can be scrolled out from under it. */
export const MessageOverLongScreen: Story = {
  beforeEach: said,
  args: { children: <>{Array.from({ length: 60 }, (_, i) => <p key={i}>Line {i + 1}</p>)}</> },
  play: async () => {
    const box = screen.getByRole('main')
    box.scrollTop = box.scrollHeight
    await expect(screen.getByText('Line 60').getBoundingClientRect().bottom).toBeLessThan(screen.getByTestId('message').getBoundingClientRect().top)
  },
}

/** On the phone it stands on the tab bar, 12px from the sides. */
export const PhoneMessage: Story = {
  beforeEach: said,
  globals: { viewport: { value: 'mobile2' } },
  play: async () => {
    const bar = screen.getByTestId('message').getBoundingClientRect()
    const box = (await screen.findByRole('main')).getBoundingClientRect()
    await expect(bar.left).toBe(12)
    await expect(Math.round(box.bottom - bar.bottom)).toBe(12)
  },
}
