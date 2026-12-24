import { DropdownMenu } from 'radix-ui'
import type { TreeNode } from '../../../data/kbHooks'
import { CheckIcon, MoreIcon } from '../../../ui/icons'
import { SteadyMenuContent } from '../../../ui/SteadyMenu'

/** A menu item; with `checked`, a menuitemcheckbox. */
export type RowMenuItem = { label: string; run: () => void; checked?: boolean }

/** A row's "⋯" button and its menu. `onChoose` keeps what was chosen; the caller runs it in `onClosed`, once the menu is gone. */
export function RowMenu({
  node,
  open,
  onOpenChange,
  onChoose,
  onClosed,
  items,
}: {
  node: TreeNode
  open: boolean
  onOpenChange: (o: boolean) => void
  onChoose: (fn: () => void) => void
  onClosed: () => void
  items: RowMenuItem[]
}) {
  return (
    <DropdownMenu.Root open={open} onOpenChange={onOpenChange}>
      <DropdownMenu.Trigger className="tree-more" aria-label={`More actions for ${node.name}`} tabIndex={-1}>
        <MoreIcon size={14} />
      </DropdownMenu.Trigger>
      <DropdownMenu.Portal>
        <SteadyMenuContent
          className="menu"
          align="start"
          sideOffset={4}
          onCloseAutoFocus={(e) => {
            e.preventDefault()
            onClosed()
          }}
        >
          {items.map((it) =>
            it.checked === undefined ? (
              <DropdownMenu.Item key={it.label} className="menu-item" onSelect={() => onChoose(it.run)}>
                {it.label}
              </DropdownMenu.Item>
            ) : (
              <DropdownMenu.CheckboxItem key={it.label} className="menu-item menu-check" checked={it.checked} onSelect={() => onChoose(it.run)}>
                {it.label}
                <DropdownMenu.ItemIndicator className="menu-check-mark">
                  <CheckIcon size={14} />
                </DropdownMenu.ItemIndicator>
              </DropdownMenu.CheckboxItem>
            ),
          )}
        </SteadyMenuContent>
      </DropdownMenu.Portal>
    </DropdownMenu.Root>
  )
}
