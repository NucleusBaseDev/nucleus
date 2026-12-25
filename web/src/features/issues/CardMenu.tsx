import { DropdownMenu } from 'radix-ui'
import { useId, useRef } from 'react'
import type { GroupField, ListGroup } from '../../data/issueView'
import { focusMovedOn } from '../../ui/focus'
import { CheckIcon, MoreIcon } from '../../ui/icons'
import { GroupMark } from './GroupMark'
import menu from '../../ui/menu.module.css'
import styles from './CardMenu.module.css'

/** What a card's Move up and Move down do: `up` and `down` are undefined at the ends of the column. */
export type CardOrder = { manual: boolean; up?: () => void; down?: () => void }

/**
 * A board card's "⋯" menu (EXPERIENCE Board card): Move up and Move down
 * within the column, and Move to… for the grouped attribute. Closing it
 * returns focus to the card, unless focus has moved on.
 */
export function CardMenu({ issueId, issueKey, column, groups, field, order, open, onOpen, onMove }: {
  issueId: string
  issueKey: string
  column: ListGroup
  groups: ListGroup[]
  field: GroupField
  order: CardOrder
  open: boolean
  onOpen: (open: boolean) => void
  onMove: (to: string) => void
}) {
  const trigger = useRef<HTMLButtonElement>(null)
  return (
    <DropdownMenu.Root open={open} onOpenChange={onOpen} modal={false}>
      <DropdownMenu.Trigger ref={trigger} className={styles.more} aria-label={`Actions for ${issueKey}`} aria-keyshortcuts="Shift+F10" data-testid="card-menu-button">
        <MoreIcon size={15} />
      </DropdownMenu.Trigger>
      <DropdownMenu.Portal>
        <DropdownMenu.Content
          className={`${menu.popup} ${styles.cardMenu}`}
          align="end"
          sideOffset={4}
          collisionPadding={8}
          sticky="always"
          data-testid="card-menu"
          onCloseAutoFocus={(e) => {
            e.preventDefault()
            if (focusMovedOn(e, trigger.current)) return
            // Grouped by label, the issue has a card in several columns: stay in this one while it is here.
            const card = `[data-issue-id="${issueId}"] [data-issue-opener]`
            const here = document.querySelector<HTMLElement>(`[data-testid="board-column"][data-drop="${CSS.escape(column.value)}"] ${card}`)
            ;(here ?? document.querySelector<HTMLElement>(card))?.focus()
          }}
        >
          <OrderItem name="Move up" run={order.up} reason={order.manual ? 'First here' : 'Sort by Manual first'} />
          <OrderItem name="Move down" run={order.down} reason={order.manual ? 'Last here' : 'Sort by Manual first'} />
          {field !== 'none' && (
            <>
              <DropdownMenu.Separator className={menu.separator} />
              <DropdownMenu.Label className={menu.menuLabel}>Move to…</DropdownMenu.Label>
              <DropdownMenu.RadioGroup value={column.value} onValueChange={(v) => v !== column.value && onMove(v)}>
                {groups.map((g) => (
                  <DropdownMenu.RadioItem key={g.value || 'none'} value={g.value} className={`${menu.menuItem} ${menu.choiceItem}`} data-testid="move-to">
                    <GroupMark group={g} field={field} />
                    <span>{g.name}</span>
                    <DropdownMenu.ItemIndicator className={menu.choiceCheck}>
                      <CheckIcon size={14} />
                    </DropdownMenu.ItemIndicator>
                  </DropdownMenu.RadioItem>
                ))}
              </DropdownMenu.RadioGroup>
            </>
          )}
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
