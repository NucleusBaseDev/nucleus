import type { Meta, StoryObj } from '@storybook/react-vite'
import { DropdownMenu } from 'radix-ui'
import { framedInDocs } from '../../.storybook/decorators'
import { Button } from './Button'
import { SteadyMenuContent } from './SteadyMenu'
import menu from './menu.module.css'

const meta = {
  component: SteadyMenuContent,
  parameters: framedInDocs(220),
  args: { className: menu.popup, align: 'start', sideOffset: 4 },
  render: (args) => (
    <DropdownMenu.Root defaultOpen>
      <DropdownMenu.Trigger asChild>
        <Button>More</Button>
      </DropdownMenu.Trigger>
      <DropdownMenu.Portal>
        <SteadyMenuContent {...args}>
          <DropdownMenu.Item className={menu.menuItem}>New page</DropdownMenu.Item>
          <DropdownMenu.Item className={menu.menuItem}>New folder</DropdownMenu.Item>
          <DropdownMenu.Item className={menu.menuItem} disabled>Not available here</DropdownMenu.Item>
        </SteadyMenuContent>
      </DropdownMenu.Portal>
    </DropdownMenu.Root>
  ),
} satisfies Meta<typeof SteadyMenuContent>
export default meta

export const Open: StoryObj<typeof meta> = {}
