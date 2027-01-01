import type { Meta, StoryObj } from '@storybook/react-vite'
import { expect, fn, screen, userEvent } from 'storybook/test'
import { localToday } from './dates'
import { MonthGrid } from './MonthGrid'

const meta = {
  component: MonthGrid,
  args: { value: '2026-12-31', onChoose: fn(), locale: 'en-GB' },
} satisfies Meta<typeof MonthGrid>
export default meta
type Story = StoryObj<typeof meta>

export const Chosen: Story = {}

/** Nothing chosen: it starts on today, which has a dot. */
export const Today: Story = {
  args: { value: '' },
  play: async () => {
    await expect(document.querySelector('[aria-current="date"]')).toHaveAttribute('data-date', localToday())
  },
}

export const Focused: Story = {
  play: async () => {
    screen.getByRole('gridcell', { selected: true }).focus()
    await userEvent.keyboard('{ArrowUp}')
    await expect(screen.getByRole('gridcell', { name: /24 December 2026/ })).toHaveFocus()
  },
}

/** Only the days from min to max. */
export const Limits: Story = { args: { value: '2026-12-16', min: '2026-12-10', max: '2026-12-22' } }

/** The names and the first day of the week follow the language. */
export const AnotherLanguage: Story = { args: { locale: 'en-US' } }
