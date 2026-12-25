import { DropdownMenu } from 'radix-ui'
import type { TreeNode } from '../../../data/kbHooks'
import { CheckIcon, MoreIcon } from '../../../ui/icons'
import { SteadyMenuContent } from '../../../ui/SteadyMenu'
import menu from '../../../ui/menu.module.css'
import more from './moreButton.module.css'
import styles from './RowMenu.module.css'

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
      <DropdownMenu.Trigger className={`${more.moreButton} ${styles.rowMore}`} aria-label={`More actions for ${node.name}`} tabIndex={-1}>
        <MoreIcon size={14} />
      </DropdownMenu.Trigger>
      <DropdownMenu.Portal>
        <SteadyMenuContent
          className={menu.popup}
          align="start"
          sideOffset={4}
          onCloseAutoFocus={(e) => {
            e.preventDefault()
            onClosed()
          }}
        >
          {items.map((it) =>
            it.checked === undefined ? (
              <DropdownMenu.Item key={it.label} className={menu.menuItem} onSelect={() => onChoose(it.run)}>
                {it.label}
              </DropdownMenu.Item>
            ) : (
              <DropdownMenu.CheckboxItem key={it.label} className={`${menu.menuItem} ${styles.checkItem}`} checked={it.checked} onSelect={() => onChoose(it.run)}>
                {it.label}
                <DropdownMenu.ItemIndicator className={styles.checkMark}>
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
