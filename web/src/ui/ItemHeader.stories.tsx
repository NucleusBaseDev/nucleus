import type { Meta, StoryObj } from '@storybook/react-vite'
import { fn } from 'storybook/test'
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
    <AppFrame rail={null} header={<ContextLogo id="story" name="Frontend" />} account={null} navigation={() => null}>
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

export const Phone: Story = { globals: { viewport: { value: 'mobile2' } } }
