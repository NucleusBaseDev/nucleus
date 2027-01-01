import type { Meta, StoryObj } from '@storybook/react-vite'
import { useState, type ComponentProps } from 'react'
import { expect, fn, screen, userEvent } from 'storybook/test'
import { CheckBox, RadioGroup } from './CheckBox'
import field from './field.module.css'

const meta = {
  component: CheckBox,
  subcomponents: { RadioGroup },
  args: { checked: false, onChange: fn(), children: 'Keep these colors anyway' },
  render: function Ticked(args) {
    const [checked, setChecked] = useState(args.checked)
    return <CheckBox {...args} checked={checked} onChange={setChecked} />
  },
} satisfies Meta<typeof CheckBox>
export default meta
type Story = StoryObj<typeof meta>

export const Empty: Story = {}

export const Checked: Story = { args: { checked: true } }

/** The words are part of what is pressed. */
export const Focused: Story = {
  play: async () => {
    await userEvent.tab()
    await userEvent.keyboard(' ')
    await expect(screen.getByRole('checkbox', { name: 'Keep these colors anyway' })).toBeChecked()
    await userEvent.click(screen.getByText('Keep these colors anyway'))
    await expect(screen.getByRole('checkbox')).not.toBeChecked()
  },
}

export const WithHelp: Story = { args: { help: 'Some text is harder to read with them.' } }

/** As in a table: its name is for screen readers. */
export const WithoutWords: Story = { args: { children: undefined, 'aria-label': 'Deactivated' } }

export const Invalid: Story = {
  args: { invalid: true, 'aria-describedby': 'problem' },
  decorators: [(Story) => <div><Story /><p className={field.fieldError} id="problem">Confirm this first.</p></div>],
}

export const Disabled: Story = { args: { disabled: true } }
export const DisabledChecked: Story = { args: { disabled: true, checked: true } }
export const Busy: Story = { args: { busy: true, checked: true } }

const Choice = (args: Partial<ComponentProps<typeof RadioGroup<string>>>) => {
  const [value, setValue] = useState(args.value ?? 'trash')
  return (
    <RadioGroup
      label="Its sub-issues"
      options={[
        { value: 'trash', label: 'Move them to the trash too' },
        { value: 'detach', label: 'Keep them as top-level issues', help: 'They keep their keys and their history.' },
      ]}
      {...args}
      value={value}
      onChange={setValue}
    />
  )
}

/** One tab stop; the arrow keys move the choice. */
export const Radios: Story = {
  render: () => <Choice />,
  play: async () => {
    await userEvent.tab()
    await userEvent.keyboard('{ArrowDown}')
    await expect(screen.getByRole('radio', { name: 'Keep them as top-level issues' })).toBeChecked()
  },
}
export const RadiosEmpty: Story = { render: () => <Choice value="" /> }
export const RadiosInvalid: Story = {
  render: () => <><Choice value="" required invalid aria-describedby="choice-problem" /><p className={field.fieldError} id="choice-problem">Choose one.</p></>,
}
export const RadiosDisabled: Story = { render: () => <Choice disabled /> }
export const RadiosBusy: Story = { render: () => <Choice busy /> }
