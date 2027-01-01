import type { Meta, StoryObj } from '@storybook/react-vite'
import { expect, fn, screen, userEvent } from 'storybook/test'
import { useRef } from 'react'
import { Button } from './Button'
import { FileButton, FileChooser, IMAGE_TYPES, type FileChooserHandle } from './FileButton'
import field from './field.module.css'

const meta = { component: FileButton, subcomponents: { FileChooser }, args: { label: 'Import', onChoose: fn() } } satisfies Meta<typeof FileButton>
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

/** The window alone, opened by something else. */
export const OpenedByAnother: Story = {
  render: function Opened({ onChoose }) {
    const chooser = useRef<FileChooserHandle>(null)
    return (
      <>
        <Button onClick={() => chooser.current?.open(IMAGE_TYPES)}>Add an image</Button>
        <FileChooser ref={chooser} data-testid="chooser" onChoose={(files) => onChoose(files[0])} />
      </>
    )
  },
  play: async ({ args }) => {
    const file = new File(['a'], 'a.txt')
    // The same file, twice.
    for (const times of [1, 2]) {
      await userEvent.upload(screen.getByTestId('chooser'), file)
      await expect(args.onChoose).toHaveBeenCalledTimes(times)
    }
  },
}
