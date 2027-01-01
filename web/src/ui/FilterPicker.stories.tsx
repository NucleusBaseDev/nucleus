import type { Meta, StoryObj } from '@storybook/react-vite'
import { expect, fn, screen, userEvent } from 'storybook/test'
import { framedInDocs } from '../../.storybook/decorators'
import { Button } from './Button'
import { FilterPicker, PickerList } from './FilterPicker'
import { LabelDot } from './LabelDot'

const meta = {
  component: FilterPicker,
  subcomponents: { PickerList },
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
    children: <Button>Labels</Button>,
  },
} satisfies Meta<typeof FilterPicker>
export default meta
type Story = StoryObj<typeof meta>

export const Closed: Story = { args: { open: false } }

export const Single: Story = {}

export const Multiple: Story = { args: { multiple: true, selected: ['l1', 'l3'] } }

export const NothingToChoose: Story = { args: { options: [], selected: [], empty: 'This project has no labels yet.' } }

/** Only the field and the list, as a long Select shows them: what can't be chosen stays in sight. */
export const ListAlone: Story = {
  render: ({ options, onChoose }) => (
    <PickerList label="Labels" hideLabel placeholder="Search" options={[...options, { value: 'l4', name: 'Archive', disabled: true }]} selected={['l2']} onChoose={onChoose} />
  ),
  play: async ({ args }) => {
    await userEvent.keyboard('re')
    await expect(screen.getAllByRole('option')).toHaveLength(2)
    await userEvent.keyboard('{ArrowDown}{Enter}')
    await expect(args.onChoose).toHaveBeenCalledWith('l3')
  },
}

/** Opened by key beside an element that is not a button. */
export const BesideAnElement: Story = { args: { children: undefined, anchor: <span>An issue’s row</span> } }
