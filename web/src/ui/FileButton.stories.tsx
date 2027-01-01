import type { Meta, StoryObj } from '@storybook/react-vite'
import { expect, fn, screen, userEvent } from 'storybook/test'
import { FileButton, IMAGE_TYPES } from './FileButton'
import field from './field.module.css'

const meta = { component: FileButton, args: { label: 'Import', onChoose: fn() } } satisfies Meta<typeof FileButton>
export default meta
type Story = StoryObj<typeof meta>

export const Plain: Story = {
  play: async ({ args }) => {
    const file = new File(['a'], 'a.txt')
    await userEvent.upload(screen.getByLabelText('Import: choose file'), file)
    await expect(args.onChoose).toHaveBeenCalledWith(file)
  },
}

export const Image: Story = { args: { label: 'Logo', text: 'Choose image', accept: IMAGE_TYPES } }

export const Focused: Story = {
  play: async () => {
    await userEvent.tab()
    await expect(screen.getByLabelText('Import: choose file')).toHaveFocus()
  },
}

/** What is wrong stands under it, and it names that. */
export const Invalid: Story = {
  args: { 'aria-describedby': 'import-problem' },
  render: (args) => (
    <>
      <FileButton {...args} />
      <p id="import-problem" role="alert" className={field.fieldError}>This file is too large.</p>
    </>
  ),
  play: async () => expect(screen.getByLabelText('Import: choose file')).toHaveAccessibleDescription('This file is too large.'),
}

export const Disabled: Story = { args: { disabled: true } }
export const Busy: Story = { args: { busy: true } }
