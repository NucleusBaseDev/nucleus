import type { Meta, StoryObj } from '@storybook/react-vite'
import { expect, fn, screen, userEvent } from 'storybook/test'
import { framedInDocs, signedIn, withRouter } from '../../.storybook/decorators'
import { Button } from './Button'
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
  argTypes: { rail: { control: false }, header: { control: false }, navigation: { control: false }, children: { control: false } },
  args: {
    rail: (
      <div>
        <a className={navItem.navItem} data-focus-ring="inset" href="#destination">A destination</a>
      </div>
    ),
    header: <ContextLogo name="Workshop" />,
    navigation: ({ shown, openDrawer }) => shown && (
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
    await userEvent.click(screen.getByRole('button', { name: 'Menu' }))
    await screen.findByRole('dialog', { name: 'Menu' })
  },
}

/** The rail starts hidden, whatever the wide window remembers. */
export const Tablet: Story = {
  globals: { viewport: { value: 'tablet' } },
  play: async () => {
    await expect(screen.queryByRole('navigation', { name: 'Workspace' })).toBeNull()
    await expect(screen.getByRole('button', { name: 'Show navigation' })).toBeVisible()
  },
}

/** Over the content, with its own button where the strip's is. */
export const TabletNavigationOpen: Story = {
  globals: { viewport: { value: 'tablet' } },
  play: async () => {
    const box = screen.getByRole('main').getBoundingClientRect()
    await userEvent.click(screen.getByRole('button', { name: 'Show navigation' }))
    await expect(await screen.findByRole('dialog', { name: 'Navigation' })).toBeVisible()
    await expect(screen.getByRole('link', { name: 'A destination' })).toHaveFocus()
    await expect(document.getElementById('content')!.getBoundingClientRect().width).toBe(box.width)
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

/** The on-screen keyboard is open: the frame is what it leaves of the page, and the content ends at it. */
export const PhoneKeyboard: Story = {
  globals: { viewport: { value: 'mobile2' } },
  args: { navigation: ({ shown }) => shown && <nav>The app’s tab bar</nav> },
  beforeEach: () => {
    const own = Object.getOwnPropertyDescriptor(window, 'visualViewport')!
    const view = Object.assign(new EventTarget(), { height: 400, offsetTop: 20, scale: 1 })
    Object.defineProperty(window, 'visualViewport', { configurable: true, value: view })
    return () => Object.defineProperty(window, 'visualViewport', own)
  },
  play: async () => {
    await expect(Math.round(screen.getByRole('main').getBoundingClientRect().bottom)).toBe(420)
    await expect(screen.getByText('The app’s tab bar')).not.toBeVisible()
  },
}
