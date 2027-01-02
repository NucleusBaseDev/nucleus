import { DropdownMenu } from 'radix-ui'
import { Fragment, useRef, type ReactNode, type RefObject } from 'react'
import { IconButton } from './Button'
import { classes } from './classes'
import { keepMovedFocus } from './focus'
import { CheckIcon, MoreIcon } from './icons'
import { Kbd } from './Kbd'
import { MenuAction } from './MenuAction'
import menu from './menu.module.css'
import styles from './MoreMenu.module.css'

export type MoreAction = {
  label: string
  /** Runs once the menu has closed and its button has the focus, so it may move the focus on. */
  run: () => void
  disabled?: boolean
  /** Why it does nothing now, such as "First here": it stays in the menu and says so. */
  reason?: string
  /** Something the action turns on and off: checked while it is on. */
  checked?: boolean
  /** The keys that do the same, shown at the right. */
  keys?: string
  /** What the menu says over it, and over the ones after it, such as "5 of 42" over the steps to another issue. */
  heading?: ReactNode
  testId: string
}

/** One of a few, chosen in the menu itself, below the actions. */
export type MoreChoice = { label: string; value: string; options: readonly { value: string; label: string }[]; onChange: (value: string) => void }

/** The "⋯" menu of an item's bar (DESIGN Issue view → More actions). Nothing shows without an action. */
export function MoreMenu({ actions, choice, buttonRef, label = 'More actions', testId = 'item-more' }: {
  actions: MoreAction[]
  choice?: MoreChoice
  /** Says what of, where there are several on a screen: "More actions for Upload limit". */
  label?: string
  testId?: string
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
        <IconButton ref={trigger} size="small" aria-label={label} data-testid={testId}>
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
          {actions.map((a) => (
            <Fragment key={a.testId}>
              {a.heading && <DropdownMenu.Label className={menu.menuLabel}>{a.heading}</DropdownMenu.Label>}
              <MoreItem action={a} onChosen={() => void (chosen.current = a.run)} />
            </Fragment>
          ))}
          {choice && (
            <>
              <DropdownMenu.Separator className={menu.separator} />
              <DropdownMenu.RadioGroup value={choice.value} aria-label={choice.label} onValueChange={(value) => void (chosen.current = () => choice.onChange(value))}>
                <DropdownMenu.Label className={menu.menuLabel}>{choice.label}</DropdownMenu.Label>
                {choice.options.map((o) => (
                  <DropdownMenu.RadioItem key={o.value} value={o.value} className={menu.menuItem}>
                    {o.label}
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

function MoreItem({ action: a, onChosen }: { action: MoreAction; onChosen: () => void }) {
  if (a.reason) return <MenuAction name={a.label} reason={a.reason} testId={a.testId} />
  const item = { className: menu.menuItem, disabled: a.disabled, onSelect: onChosen, 'data-testid': a.testId }
  if (a.checked === undefined) return <DropdownMenu.Item {...item}>{a.label}{a.keys && <Kbd className={styles.keys} aria-hidden="true">{a.keys}</Kbd>}</DropdownMenu.Item>
  return (
    <DropdownMenu.CheckboxItem {...item} checked={a.checked}>
      {a.label}
      <DropdownMenu.ItemIndicator className={menu.choiceCheck}>
        <CheckIcon size={14} />
      </DropdownMenu.ItemIndicator>
    </DropdownMenu.CheckboxItem>
  )
}
