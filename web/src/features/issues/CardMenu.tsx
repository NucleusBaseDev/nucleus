import { DropdownMenu } from 'radix-ui'
import type { GroupField, ListGroup } from '../../data/issueView'
import { CheckIcon } from '../../ui/icons'
import { GroupMark } from './GroupMark'
import { OrderMenu, type MenuOrder } from './OrderMenu'
import menu from '../../ui/menu.module.css'
import styles from './CardMenu.module.css'

/**
 * A board card's "⋯" menu (EXPERIENCE Board card): Move up and Move down
 * within the column, and Move to… for the grouped attribute (not to a person
 * who can't be assigned any more). Closing it
 * returns focus to the card.
 */
export function CardMenu({ issueId, issueKey, column, groups, field, order, open, onOpen, onMove }: {
  issueId: string
  issueKey: string
  column: ListGroup
  groups: ListGroup[]
  field: GroupField
  order: MenuOrder
  open: boolean
  onOpen: (open: boolean) => void
  onMove: (to: string) => void
}) {
  return (
    <OrderMenu
      issueKey={issueKey}
      order={order}
      open={open}
      onOpen={onOpen}
      className={styles.corner}
      testId="card-menu"
      returnFocus={() => {
        // Grouped by label, the issue has a card in several columns: stay in this one while it is here.
        const card = `[data-issue-id="${issueId}"] [data-issue-opener]`
        const here = document.querySelector<HTMLElement>(`[data-testid="board-column"][data-drop="${CSS.escape(column.value)}"] ${card}`)
        return here ?? document.querySelector<HTMLElement>(card)
      }}
    >
      {field !== 'none' && (
        <>
          <DropdownMenu.Separator className={menu.separator} />
          <DropdownMenu.Label className={menu.menuLabel}>Move to…</DropdownMenu.Label>
          <DropdownMenu.RadioGroup value={column.value} onValueChange={(v) => v !== column.value && onMove(v)}>
            {groups.filter((g) => !g.left || g.value === column.value).map((g) => (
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
    </OrderMenu>
  )
}
