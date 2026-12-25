import { DropdownMenu, Slot } from 'radix-ui'
import type { MouseEvent, ReactNode } from 'react'
import menu from '../../../ui/menu.module.css'

/** Leaves the menu for the link that was clicked; undefined where the link leads to the open screen. */
export type Leave = (e: MouseEvent) => void

/** A link as an entry of the account menus: an item of a dropdown menu, or a plain link in the phone's account sheet. */
export function MenuEntry({ sheet, onClick, children }: { sheet: boolean; onClick: Leave | undefined; children: ReactNode }) {
  if (sheet) {
    return (
      <Slot.Root className={menu.menuItem} data-focus-ring="inset" onClick={onClick}>
        {children}
      </Slot.Root>
    )
  }
  return (
    <DropdownMenu.Item className={menu.menuItem} asChild onClick={onClick}>
      {children}
    </DropdownMenu.Item>
  )
}
