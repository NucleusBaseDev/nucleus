import { DropdownMenu } from 'radix-ui'
import { useId, useRef, type ReactNode } from 'react'
import { IconButton } from '../../ui/Button'
import { classes } from '../../ui/classes'
import { focusMovedOn } from '../../ui/focus'
import { MoreIcon } from '../../ui/icons'
import menu from '../../ui/menu.module.css'
import styles from './OrderMenu.module.css'

/** What Move up and Move down do: `up` and `down` are undefined at the ends. */
export type MenuOrder = { manual: boolean; up?: () => void; down?: () => void }

/**
 * The "⋯" button of a board card or a list row, and its menu: Move up, Move
 * down and then `children`. `className` places the button. Closing the menu
 * returns focus to `returnFocus`, unless focus has moved on. The test ids are
 * `${testId}` and `${testId}-button`.
 */
export function OrderMenu({ issueKey, order, open, onOpen, returnFocus, className, testId, children }: {
  issueKey: string
  order: MenuOrder
  open: boolean
  onOpen: (open: boolean) => void
  returnFocus: () => HTMLElement | null
  className: string
  testId: string
  children?: ReactNode
}) {
  const trigger = useRef<HTMLButtonElement>(null)
  return (
    <DropdownMenu.Root open={open} onOpenChange={onOpen} modal={false}>
      <DropdownMenu.Trigger asChild>
        <IconButton ref={trigger} size="small" className={classes(styles.more, className)} aria-label={`Actions for ${issueKey}`} aria-keyshortcuts="Shift+F10" data-testid={`${testId}-button`}>
          <MoreIcon size={15} />
        </IconButton>
      </DropdownMenu.Trigger>
      <DropdownMenu.Portal>
        <DropdownMenu.Content
          className={`${menu.popup} ${styles.orderMenu}`}
          align="end"
          sideOffset={4}
          collisionPadding={8}
          sticky="always"
          data-testid={testId}
          onCloseAutoFocus={(e) => {
            e.preventDefault()
            if (!focusMovedOn(e, trigger.current)) returnFocus()?.focus()
          }}
        >
          <OrderItem name="Move up" run={order.up} reason={order.manual ? 'First here' : 'Sort by Manual first'} />
          <OrderItem name="Move down" run={order.down} reason={order.manual ? 'Last here' : 'Sort by Manual first'} />
          {children}
        </DropdownMenu.Content>
      </DropdownMenu.Portal>
    </DropdownMenu.Root>
  )
}

/** Without `run` the item stays focusable and says why it does nothing. */
function OrderItem({ name, run, reason }: { name: string; run?: () => void; reason: string }) {
  const id = useId()
  return (
    <DropdownMenu.Item
      className={`${menu.menuItem} ${styles.orderItem}`}
      aria-label={name}
      aria-disabled={!run || undefined}
      aria-describedby={run ? undefined : id}
      onSelect={(e) => (run ? run() : e.preventDefault())}
    >
      <span>{name}</span>
      {!run && <span id={id} className={styles.reason}>{reason}</span>}
    </DropdownMenu.Item>
  )
}
