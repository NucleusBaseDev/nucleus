import type { Meta, StoryObj } from '@storybook/react-vite'
import { expect, fn, screen, within } from 'storybook/test'
import { framedInDocs, signedIn, withRouter } from '../../.storybook/decorators'
import { AppFrame } from './AppFrame'
import { Button, IconButton } from './Button'
import { ContextLogo } from './ContextLogo'
import { CopyIcon } from './icons'
import { ItemHeader, ItemPath } from './ItemHeader'
import { MoreMenu } from './MoreMenu'
import { PanelToggle } from './PanelToggle'

/** In the frame, whose top strip it fills. */
const meta = {
  component: ItemHeader,
  subcomponents: { ItemPath },
  parameters: { layout: 'fullscreen', ...framedInDocs(260) },
  decorators: [withRouter, signedIn()],
  argTypes: { path: { control: false }, copy: { control: false }, afterPath: { control: false }, steps: { control: false }, actions: { control: false }, actionsRef: { control: false }, side: { control: false } },
  args: {
    onBack: fn(),
    path: <ItemPath steps={[{ name: 'Frontend' }, { name: 'FEN-260', isKey: true }]} />,
    copy: <IconButton size="small" aria-label="Copy for agent"><CopyIcon /></IconButton>,
    actions: (
      <>
        <Button kind="quiet" size="small">Edit</Button>
        <MoreMenu actions={[{ label: 'Save version', run: fn(), testId: 'save' }]} />
      </>
    ),
    side: <PanelToggle side="right" shown onToggle={fn()} />,
  },
  render: (args) => (
    <AppFrame rail={null} header={<ContextLogo id="story" name="Frontend" />} navigation={() => null}>
      <ItemHeader {...args} />
      <p>The item’s content</p>
    </AppFrame>
  ),
} satisfies Meta<typeof ItemHeader>
export default meta
type Story = StoryObj<typeof meta>

export const Issue: Story = {}

/** The steps before the last give way first. */
export const LongPath: Story = {
  args: { path: <ItemPath steps={['The workspace of a large organization', 'A folder with quite a long name', 'Another folder on the way down', 'Plans'].map((name) => ({ name }))} /> },
}

/** What a screen puts after the path gives way before the path does. */
export const AfterThePath: Story = {
  args: { afterPath: <span style={{ overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>Let the desktop board use the full width of the window, also when the rail is hidden</span> },
}

const phone = { viewport: { value: 'mobile2' } }

const onePhoneRow = async () => {
  const row = await screen.findByTestId('phone-header')
  await expect(await within(row).findByRole('button', { name: 'Back' })).toBeVisible()
  await expect(within(row).queryByRole('button', { name: 'Menu' })).toBeNull()
  await expect(row.getBoundingClientRect().height).toBeLessThanOrEqual(57)
  await expect(row.scrollWidth).toBeLessThanOrEqual(row.clientWidth)
}

const key = <ItemPath steps={[{ name: 'FEN-260', isKey: true }]} />
const nameOf = (name: string) => <button type="button" aria-hidden="true" tabIndex={-1} data-item-name="" style={{ overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap', border: 0, background: 'none', font: 'inherit', textAlign: 'left' }}>{name}</button>

/** Back stands for the Menu button, and there are no steps and no panel toggle. */
export const Phone: Story = { args: { path: key }, globals: phone, play: onePhoneRow }

/** Once its large title has scrolled away an issue's name stands under its key. */
export const PhoneScrolled: Story = { args: { path: key, afterPath: nameOf('Let the desktop board use the full width of the window') }, globals: phone, play: onePhoneRow }

/** A page's name takes the place of its folder. */
export const PhonePageScrolled: Story = {
  args: { path: <ItemPath steps={[{ name: 'Plans' }]} />, afterPath: nameOf('Build order for the first release of Nucleus') },
  globals: phone,
  play: async () => {
    await onePhoneRow()
    await expect(screen.getByText('Plans')).not.toBeVisible()
  },
}
