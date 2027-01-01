import { DropdownMenu } from 'radix-ui'
import { useRef } from 'react'
import type { TreeNode } from '../../../data/kbHooks'
import { IconButton } from '../../../ui/Button'
import { CheckIcon, MoreIcon } from '../../../ui/icons'
import { SteadyMenuContent } from '../../../ui/SteadyMenu'
import menu from '../../../ui/menu.module.css'
import styles from './RowMenu.module.css'

/** A menu item; with `checked`, a menuitemcheckbox. */
export type RowMenuItem = { label: string; run: (restoreRow: () => void) => void; checked?: boolean }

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
  onChoose: (fn: RowMenuItem['run']) => void
  onClosed: (restoreRow: () => void) => void
  items: RowMenuItem[]
}) {
  const trigger = useRef<HTMLButtonElement>(null)
  return (
    <DropdownMenu.Root open={open} onOpenChange={onOpenChange}>
      <DropdownMenu.Trigger asChild>
        <IconButton ref={trigger} size="small" className={styles.rowMore} aria-label={`More actions for ${node.name}`} tabIndex={-1}>
          <MoreIcon size={14} />
        </IconButton>
      </DropdownMenu.Trigger>
      <DropdownMenu.Portal>
        <SteadyMenuContent
          className={menu.popup}
          align="start"
          sideOffset={4}
          onCloseAutoFocus={(e) => {
            // The tree row is the tab stop. SteadyMenuContent already cancelled
            // restoration if another control took focus. Always run the choice.
            const restore = !e.defaultPrevented
            e.preventDefault()
            onClosed(() => {
              if (restore) trigger.current?.closest<HTMLElement>('[data-tree-row]')?.focus()
            })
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
