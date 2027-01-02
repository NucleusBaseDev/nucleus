import type { Meta, StoryObj } from '@storybook/react-vite'
import { useRef } from 'react'
import { expect, within } from 'storybook/test'
import { framedInDocs, signedIn, withRouter } from '../../.storybook/decorators'
import { AppFrame } from './AppFrame'
import { ContextLogo } from './ContextLogo'
import { ItemHeader, ItemPath } from './ItemHeader'
import { ItemName } from './ItemName'

function Item({ name }: { name: string }) {
  const title = useRef<HTMLHeadingElement>(null)
  return (
    <>
      <ItemHeader onBack={() => {}} path={<ItemPath steps={[{ name: 'Nucleus' }, { name: 'Plans' }]} />} afterPath={<ItemName name={name} title={title} />} side={null} />
      <h1 ref={title} tabIndex={-1}>{name}</h1>
      {Array.from({ length: 60 }, (_, i) => <p key={i}>A line of the text {i + 1}</p>)}
    </>
  )
}

/** In the header of an item whose large title has scrolled away. */
const meta = {
  component: ItemName,
  parameters: { layout: 'fullscreen', ...framedInDocs(320) },
  decorators: [withRouter, signedIn()],
  argTypes: { title: { control: false } },
  args: { name: 'Build order for the first release', title: { current: null } },
  render: ({ name }) => (
    <div style={{ height: '100dvh' }}>
      <AppFrame rail={null} header={<ContextLogo id="story" name="Nucleus" />} navigation={() => null}>
        <Item name={name} />
      </AppFrame>
    </div>
  ),
  play: async ({ canvasElement }) => {
    canvasElement.querySelector('#content')!.scrollTop = 400
    await expect(await within(canvasElement).findByTestId('item-name')).toBeVisible()
  },
} satisfies Meta<typeof ItemName>
export default meta
type Story = StoryObj<typeof meta>

export const Scrolled: Story = {}

/** It shortens before the path does. */
export const LongName: Story = { args: { name: 'Let the desktop board use the full width of the window, also when the rail is hidden, on every screen that is wide enough for it' } }

export const Phone: Story = { globals: { viewport: { value: 'mobile2' } } }
