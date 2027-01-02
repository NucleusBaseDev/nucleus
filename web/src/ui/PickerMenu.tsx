import { DropdownMenu } from 'radix-ui'
import { Fragment, useRef, type ComponentPropsWithoutRef, type KeyboardEvent, type ReactNode } from 'react'
import { classes } from './classes'
import { keepMovedFocus } from './focus'
import { CheckIcon } from './icons'
import { Kbd } from './Kbd'
import menu from './menu.module.css'
import styles from './PickerMenu.module.css'

/** One choice of a picker: its value, words and icon. */
export type PickerOption = {
  value: string
  name: string
  icon?: ReactNode
  /** A project's prefix after the name, in the font of keys. */
  detail?: string
  /** A heading over this option and the ones after it with the same groupId. */
  group?: string
  groupId?: string
}

export type PickerTriggerProps = ComponentPropsWithoutRef<typeof DropdownMenu.Trigger> & {
  'data-category'?: string
  'data-celebrate'?: string
  'data-empty'?: string
  'data-on'?: string
  'data-testid'?: string
}

/** How long a letter typed in a menu waits for the next one: Radix's type-ahead. */
const TYPE_AHEAD_MS = 1000

/**
 * Presses the nth entry of an open menu for the key n, 1 to 9. A number that
 * goes on with a name being typed ("phase 2") is left to the menu's type-ahead.
 */
function useNumberKeys(options: PickerOption[]) {
  const typed = useRef({ text: '', at: 0 })
  return (e: KeyboardEvent<HTMLElement>) => {
    if (e.key.length !== 1 || e.ctrlKey || e.metaKey || e.altKey) return
    const before = e.timeStamp - typed.current.at < TYPE_AHEAD_MS ? typed.current.text : ''
    const text = before + e.key.toLowerCase()
    const inName = !!before && options.some((o) => o.name.toLowerCase().startsWith(text))
    if (!/[1-9]/.test(e.key) || inName) {
      typed.current = { text, at: e.timeStamp }
      return
    }
    const item = e.currentTarget.querySelectorAll<HTMLElement>('[role="menuitemradio"]')[Number(e.key) - 1]
    if (!item || e.repeat) return
    e.preventDefault()
    item.click()
  }
}

/**
 * An attribute picker (EXPERIENCE Menus): the options in order, the current
 * one checked; choosing another runs onChoose. The trigger is the child (a
 * button). Status, type and priority share it.
 */
export function PickerMenu({
  label,
  testId,
  options,
  current,
  onChoose,
  open,
  onOpenChange,
  children,
  align = 'start',
  triggerProps,
  numbered = false,
  sheet = false,
  onCloseAutoFocus,
}: {
  label: string
  testId: string
  options: PickerOption[]
  current: string
  onChoose: (value: string) => void
  open?: boolean
  onOpenChange?: (open: boolean) => void
  children: ReactNode
  align?: 'start' | 'end'
  triggerProps: PickerTriggerProps
  /** Each of the first nine options shows its number, which chooses it; the current one shows its check instead. */
  numbered?: boolean
  /** On the phone it opens from the foot of the screen. */
  sheet?: boolean
  /** Runs as the menu closes, before focus returns to the trigger (preventDefault keeps it where it goes next). */
  onCloseAutoFocus?: (e: Event) => void
}) {
  const onNumber = useNumberKeys(options)
  return (
    <DropdownMenu.Root open={open} onOpenChange={onOpenChange}>
      <DropdownMenu.Trigger {...triggerProps}>{children}</DropdownMenu.Trigger>
      <DropdownMenu.Portal>
        <DropdownMenu.Content className={classes(menu.popup, sheet && styles.sheet)} align={align} sideOffset={4} collisionPadding={8} data-testid={testId} onKeyDown={numbered ? onNumber : undefined} onCloseAutoFocus={(e) => {
          keepMovedFocus(e)
          onCloseAutoFocus?.(e)
        }}>
          <DropdownMenu.Label className={menu.menuLabel}>{label}</DropdownMenu.Label>
          <DropdownMenu.RadioGroup
            value={current}
            onValueChange={(value) => {
              if (value !== current) onChoose(value)
            }}
          >
            {options.map((o, i) => {
              const key = numbered && i < 9 && o.value !== current ? String(i + 1) : undefined
              return (
                <Fragment key={o.value}>
                  {o.group && o.groupId !== options[i - 1]?.groupId && <DropdownMenu.Label className={menu.menuLabel}>{o.group}</DropdownMenu.Label>}
                  <DropdownMenu.RadioItem value={o.value} className={`${menu.menuItem} ${menu.choiceItem}`} aria-keyshortcuts={key} textValue={o.name}>
                    {o.icon}
                    <span>{o.name}</span>
                    {o.detail && <span className={menu.choiceDetail}>{o.detail}</span>}
                    <DropdownMenu.ItemIndicator className={menu.choiceCheck}>
                      <CheckIcon size={14} />
                    </DropdownMenu.ItemIndicator>
                    {key && <Kbd className={menu.choiceKey} aria-hidden="true">{key}</Kbd>}
                  </DropdownMenu.RadioItem>
                </Fragment>
              )
            })}
          </DropdownMenu.RadioGroup>
        </DropdownMenu.Content>
      </DropdownMenu.Portal>
    </DropdownMenu.Root>
  )
}
