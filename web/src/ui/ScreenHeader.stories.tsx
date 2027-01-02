import type { Meta, StoryObj } from '@storybook/react-vite'
import { expect, screen } from 'storybook/test'
import { framedInDocs, signedIn, withRouter } from '../../.storybook/decorators'
import { AppFrame } from './AppFrame'
import { Button } from './Button'
import { ContextLogo } from './ContextLogo'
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
    <AppFrame rail={null} header={<ContextLogo id="story" name="Frontend" />} account={null} navigation={() => null}>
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

export const Phone: Story = { globals: { viewport: { value: 'mobile2' } } }
