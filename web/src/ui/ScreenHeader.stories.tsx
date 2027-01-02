import type { Meta, StoryObj } from '@storybook/react-vite'
import { expect, fn, screen } from 'storybook/test'
import { framedInDocs, signedIn, withRouter } from '../../.storybook/decorators'
import { AppFrame } from './AppFrame'
import { Button, IconButton } from './Button'
import { ContextLogo } from './ContextLogo'
import { FilterIcon, TrackIcon } from './icons'
import { MoreMenu } from './MoreMenu'
import { ScreenHeader } from './ScreenHeader'

const LONG = 'The name of a project that is much longer than any strip has room for, and then some more'

/** In the frame, whose top strip it fills. */
const meta = {
  component: ScreenHeader,
  parameters: { layout: 'fullscreen', ...framedInDocs(260) },
  decorators: [withRouter, signedIn()],
  argTypes: { children: { control: false }, summary: { control: false }, headingRef: { control: false } },
  args: {
    title: 'Frontend',
    summary: '5 open',
    children: (
      <>
        <Button>Filter</Button>
        <Button>Sort</Button>
      </>
    ),
  },
  render: (args) => (
    <AppFrame rail={null} header={<ContextLogo id="story" name="Frontend" />} navigation={() => null}>
      <ScreenHeader {...args} />
      <p>The screen’s content</p>
    </AppFrame>
  ),
} satisfies Meta<typeof ScreenHeader>
export default meta
type Story = StoryObj<typeof meta>

export const InTheStrip: Story = {}

/** The title is shortened, and the buttons stay. */
export const LongTitle: Story = {
  args: { title: LONG },
  play: async () => {
    const heading = screen.getByRole('heading', { name: LONG })
    await expect(heading.scrollWidth).toBeGreaterThan(heading.clientWidth)
    await expect(screen.getByRole('button', { name: 'Sort' }).getBoundingClientRect().right).toBeLessThan(screen.getByRole('main').getBoundingClientRect().right)
  },
}

/** A screen that isn't about one workspace or project, such as Search. */
export const WithoutTile: Story = { args: { title: 'Search', summary: '5 results in Nucleus', tile: false, children: undefined } }

/** The name of an area; the screen's own heading is in the content. */
export const Area: Story = { args: { title: 'Settings', summary: undefined, tile: false, area: true, children: undefined } }

const onPhone = {
  globals: { viewport: { value: 'mobile2' } },
  args: {
    children: (
      <>
        <IconButton aria-label="Show as board"><TrackIcon size={20} /></IconButton>
        <IconButton aria-label="Filter"><FilterIcon size={20} /></IconButton>
        <MoreMenu actions={[{ label: 'Sort: Priority', run: fn(), testId: 'sort' }]} />
      </>
    ),
  },
}

/** In the header row: the summary is only said. */
export const Phone: Story = onPhone

/** The title is shortened, and the row stays one line. */
export const PhoneLongTitle: Story = {
  ...onPhone,
  args: { ...onPhone.args, title: LONG },
  play: async () => {
    const row = await screen.findByTestId('phone-header')
    await screen.findByRole('heading', { name: LONG })
    await expect(row.getBoundingClientRect().height).toBeLessThanOrEqual(57)
    await expect(row.scrollWidth).toBeLessThanOrEqual(row.clientWidth)
  },
}
