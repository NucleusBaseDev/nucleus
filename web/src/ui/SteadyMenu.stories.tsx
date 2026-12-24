import type { Meta, StoryObj } from '@storybook/react-vite'
import { DropdownMenu } from 'radix-ui'
import { SteadyMenuContent } from './SteadyMenu'

const meta = {
  component: SteadyMenuContent,
  args: { className: 'menu', align: 'start', sideOffset: 4 },
  render: (args) => (
    <DropdownMenu.Root defaultOpen>
      <DropdownMenu.Trigger className="btn-ghost">More</DropdownMenu.Trigger>
      <DropdownMenu.Portal>
        <SteadyMenuContent {...args}>
          <DropdownMenu.Item className="menu-item">New page</DropdownMenu.Item>
          <DropdownMenu.Item className="menu-item">New folder</DropdownMenu.Item>
          <DropdownMenu.Item className="menu-item" disabled>Not available here</DropdownMenu.Item>
        </SteadyMenuContent>
      </DropdownMenu.Portal>
    </DropdownMenu.Root>
  ),
} satisfies Meta<typeof SteadyMenuContent>
export default meta

export const Open: StoryObj<typeof meta> = {}
