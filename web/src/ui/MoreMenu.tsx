import { DropdownMenu } from 'radix-ui'
import { useRef, type RefObject } from 'react'
import { IconButton } from './Button'
import { classes } from './classes'
import { keepMovedFocus } from './focus'
import { CheckIcon, MoreIcon } from './icons'
import { Kbd } from './Kbd'
import menu from './menu.module.css'
import styles from './MoreMenu.module.css'

export type MoreAction = {
  label: string
  /** Runs once the menu has closed and its button has the focus, so it may move the focus on. */
  run: () => void
  disabled?: boolean
  /** Something the action turns on and off: checked while it is on. */
  checked?: boolean
  /** The keys that do the same, shown at the right. */
  keys?: string
  testId: string
}

/** The "⋯" menu of an item's bar (DESIGN Issue view → More actions). Nothing shows without an action. */
export function MoreMenu({ actions, buttonRef }: {
  actions: MoreAction[]
  /** Given the menu's button. */
  buttonRef?: RefObject<HTMLButtonElement | null>
}) {
  const own = useRef<HTMLButtonElement>(null)
  const trigger = buttonRef ?? own
  const chosen = useRef<(() => void) | null>(null)
  if (!actions.length) return null
  return (
    <DropdownMenu.Root>
      <DropdownMenu.Trigger asChild>
        <IconButton ref={trigger} size="small" aria-label="More actions" data-testid="item-more">
          <MoreIcon size={15} />
        </IconButton>
      </DropdownMenu.Trigger>
      <DropdownMenu.Portal>
        <DropdownMenu.Content
          className={classes(menu.popup, styles.popup)}
          align="end"
          sideOffset={4}
          onCloseAutoFocus={(e) => {
            const run = chosen.current
            chosen.current = null
            if (!run) return keepMovedFocus(e)
            e.preventDefault()
            trigger.current?.focus()
            run()
          }}
        >
          {actions.map((a) => {
            const item = { className: menu.menuItem, disabled: a.disabled, onSelect: () => void (chosen.current = a.run), 'data-testid': a.testId }
            if (a.checked === undefined) return <DropdownMenu.Item key={a.testId} {...item}>{a.label}{a.keys && <Kbd className={styles.keys} aria-hidden="true">{a.keys}</Kbd>}</DropdownMenu.Item>
            return (
              <DropdownMenu.CheckboxItem key={a.testId} {...item} checked={a.checked}>
                {a.label}
                <DropdownMenu.ItemIndicator className={menu.choiceCheck}>
                  <CheckIcon size={14} />
                </DropdownMenu.ItemIndicator>
              </DropdownMenu.CheckboxItem>
            )
          })}
        </DropdownMenu.Content>
      </DropdownMenu.Portal>
    </DropdownMenu.Root>
  )
}
