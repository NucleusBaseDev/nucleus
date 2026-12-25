import type { Meta, StoryObj } from '@storybook/react-vite'
import { fn } from 'storybook/test'
import { framedInDocs } from '../../.storybook/decorators'
import { FilterPicker } from './FilterPicker'
import { LabelDot } from './LabelDot'
import button from './button.module.css'

const meta = {
  component: FilterPicker,
  parameters: framedInDocs(300),
  args: {
    label: 'Labels',
    testId: 'labels-picker',
    placeholder: 'Filter labels',
    options: [
      { value: 'l1', name: 'Design', icon: <LabelDot color="violet" /> },
      { value: 'l2', name: 'Regression', icon: <LabelDot color="red" /> },
      { value: 'l3', name: 'Release', icon: <LabelDot color="jade" /> },
    ],
    selected: ['l2'],
    open: true,
    onOpenChange: fn(),
    onChoose: fn(),
    children: <button type="button" className={button.ghostButton}>Labels</button>,
  },
} satisfies Meta<typeof FilterPicker>
export default meta
type Story = StoryObj<typeof meta>

export const Closed: Story = { args: { open: false } }

export const Single: Story = {}

export const Multiple: Story = { args: { multiple: true, selected: ['l1', 'l3'] } }

export const NothingToChoose: Story = { args: { options: [], selected: [], empty: 'This project has no labels yet.' } }

/** Opened by key beside an element that is not a button. */
export const BesideAnElement: Story = { args: { children: undefined, anchor: <span>An issue’s row</span> } }
