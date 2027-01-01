import type { Meta, StoryObj } from '@storybook/react-vite'
import { fn } from 'storybook/test'
import { framedInDocs, signedIn, withRouter } from '../../.storybook/decorators'
import { AppFrame } from './AppFrame'
import { ItemHeader, ItemPath } from './ItemHeader'
import { ItemLayout } from './ItemLayout'
import { PanelToggle } from './PanelToggle'

const lines = (n: number, what: string) => Array.from({ length: n }, (_, i) => <p key={i}>{what} {i + 1}</p>)

/** In the frame, whose content box scrolls the text. */
const meta = {
  component: ItemLayout,
  parameters: { layout: 'fullscreen', ...framedInDocs(420) },
  decorators: [withRouter, signedIn()],
  argTypes: { side: { control: false }, children: { control: false } },
  args: { sideShown: true, side: lines(3, 'Field'), children: lines(40, 'A line of the text') },
  render: (args) => (
    <div style={{ height: '100dvh' }}>
      <AppFrame rail={null} header={null} account={null} navigation={() => null}>
        <article data-fill-box="" style={{ containerType: 'inline-size', display: 'flex', flexDirection: 'column' }}>
          <ItemHeader path={<ItemPath steps={[{ name: 'Nucleus' }, { name: 'Plans' }]} />} side={<PanelToggle side="right" shown={args.sideShown} onToggle={fn()} />} />
          <ItemLayout {...args} />
        </article>
      </AppFrame>
    </div>
  ),
} satisfies Meta<typeof ItemLayout>
export default meta
type Story = StoryObj<typeof meta>

/** The right column fits: it never scrolls. */
export const ColumnFits: Story = {}

/** It doesn't fit: it scrolls on its own, and takes the focus for the keys that scroll. */
export const ColumnScrolls: Story = { args: { side: lines(40, 'Backlink') } }

export const ColumnHidden: Story = { args: { sideShown: false } }

/** Below the text, in one scroll. */
export const Phone: Story = { globals: { viewport: { value: 'mobile2' } } }
