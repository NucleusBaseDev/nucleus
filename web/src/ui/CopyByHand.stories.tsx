import type { Meta, StoryObj } from '@storybook/react-vite'
import { expect, screen, waitFor } from 'storybook/test'
import { framedInDocs } from '../../.storybook/decorators'
import { CopyByHand } from './CopyByHand'
import { closeCopyByHand, copyForAgent } from './copyForAgent'

const LINE = 'Build order for the first release, section "Start now" (nucleus://page/019a0000-0000-7000-8000-000000000001#019a0000-0000-7000-8000-000000000002)'

const meta = {
  component: CopyByHand,
  parameters: framedInDocs(320),
  beforeEach: async () => {
    // A browser that refuses.
    Object.defineProperty(navigator, 'clipboard', { configurable: true, value: undefined })
    await copyForAgent(LINE)
    return () => {
      Reflect.deleteProperty(navigator, 'clipboard')
      closeCopyByHand()
    }
  },
} satisfies Meta<typeof CopyByHand>
export default meta
type Story = StoryObj<typeof meta>

/** The line is selected: the keys or the phone's own menu copy it. */
export const Refused: Story = {
  play: async () => {
    const line = await screen.findByRole<HTMLTextAreaElement>('textbox', { name: 'Line for your agent' })
    await waitFor(() => expect(line).toHaveFocus())
    await expect(line.value.slice(line.selectionStart, line.selectionEnd)).toBe(LINE)
  },
}
