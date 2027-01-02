import type { Meta, StoryObj } from '@storybook/react-vite'
import { DropdownMenu } from 'radix-ui'
import { fn } from 'storybook/test'
import { framedInDocs } from '../../.storybook/decorators'
import { Button } from './Button'
import { MenuAction } from './MenuAction'
import menu from './menu.module.css'

const meta = {
  component: MenuAction,
  parameters: framedInDocs(200),
  decorators: [(Story) => (
    <DropdownMenu.Root open modal={false}>
      <DropdownMenu.Trigger asChild><Button>Order</Button></DropdownMenu.Trigger>
      <DropdownMenu.Portal>
        <DropdownMenu.Content className={menu.popup} align="start" sideOffset={4}><Story /></DropdownMenu.Content>
      </DropdownMenu.Portal>
    </DropdownMenu.Root>
  )],
  args: { name: 'Move up', reason: 'First here' },
} satisfies Meta<typeof MenuAction>
export default meta
type Story = StoryObj<typeof meta>

export const Ready: Story = { args: { run: fn() } }
export const NothingToDo: Story = {}
