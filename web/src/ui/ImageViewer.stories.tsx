import type { Meta, StoryObj } from '@storybook/react-vite'
import { expect, fn, screen, userEvent } from 'storybook/test'
import { framedInDocs } from '../../.storybook/decorators'
import { ImageViewer } from './ImageViewer'

/** A drawing of this size, with a grid that shows how far it is zoomed. */
const drawing = (width: number, height: number) =>
  'data:image/svg+xml,' +
  encodeURIComponent(
    `<svg xmlns="http://www.w3.org/2000/svg" width="${width}" height="${height}">
      <defs><pattern id="grid" width="80" height="80" patternUnits="userSpaceOnUse"><path d="M80 0H0V80" fill="none" stroke="#5FD3C1" stroke-width="2"/></pattern></defs>
      <rect width="100%" height="100%" fill="#0A6F62"/><rect width="100%" height="100%" fill="url(#grid)"/>
      <circle cx="50%" cy="50%" r="60" fill="#E8FFF7"/>
    </svg>`,
  )

const meta = {
  component: ImageViewer,
  parameters: framedInDocs(480),
  args: { url: drawing(320, 200), opener: { current: null }, onClose: fn() },
} satisfies Meta<typeof ImageViewer>
export default meta
type Story = StoryObj<typeof meta>

/** Smaller than the window: at its real size, with nothing to zoom. */
export const Fits: Story = {}

export const LargerThanTheWindow: Story = {
  args: { url: drawing(3200, 2000), description: 'Floor plan of the ground floor' },
}

export const RealSize: Story = {
  args: LargerThanTheWindow.args,
  play: async () => {
    await userEvent.click(await screen.findByRole('button', { name: 'Show real size' }))
    await expect(screen.getByRole('button', { name: 'Fit to window' })).toBeVisible()
  },
}

/** A drawing without a size of its own is never too small. */
export const DrawingWithoutASize: Story = {
  args: { url: drawing(320, 200).replace('width%3D%22320%22%20height%3D%22200%22', 'viewBox%3D%220%200%20320%20200%22'), scalable: true, description: 'A drawing' },
}

export const WithCaption: Story = {
  args: { url: drawing(1600, 900), description: 'A grid of squares around a white circle', caption: 'Figure 2. The grid after the change' },
}

/** The image can’t be read any more. */
export const Unavailable: Story = {
  args: { url: 'data:image/png;base64,AAAA', description: 'A missing picture' },
}
