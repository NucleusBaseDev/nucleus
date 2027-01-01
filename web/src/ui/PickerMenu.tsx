import { DropdownMenu } from 'radix-ui'
import { Fragment, type ComponentPropsWithoutRef, type ReactNode } from 'react'
import { keepMovedFocus } from './focus'
import { CheckIcon } from './icons'
import menu from './menu.module.css'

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
  /** Runs as the menu closes, before focus returns to the trigger (preventDefault keeps it where it goes next). */
  onCloseAutoFocus?: (e: Event) => void
}) {
  return (
    <DropdownMenu.Root open={open} onOpenChange={onOpenChange}>
      <DropdownMenu.Trigger {...triggerProps}>{children}</DropdownMenu.Trigger>
      <DropdownMenu.Portal>
        <DropdownMenu.Content className={menu.popup} align={align} sideOffset={4} collisionPadding={8} data-testid={testId} onCloseAutoFocus={(e) => {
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
            {options.map((o, i) => (
              <Fragment key={o.value}>
                {o.group && o.groupId !== options[i - 1]?.groupId && <DropdownMenu.Label className={menu.menuLabel}>{o.group}</DropdownMenu.Label>}
                <DropdownMenu.RadioItem value={o.value} className={`${menu.menuItem} ${menu.choiceItem}`}>
                  {o.icon}
                  <span>{o.name}</span>
                  {o.detail && <span className={menu.choiceDetail}>{o.detail}</span>}
                  <DropdownMenu.ItemIndicator className={menu.choiceCheck}>
                    <CheckIcon size={14} />
                  </DropdownMenu.ItemIndicator>
                </DropdownMenu.RadioItem>
              </Fragment>
            ))}
          </DropdownMenu.RadioGroup>
        </DropdownMenu.Content>
      </DropdownMenu.Portal>
    </DropdownMenu.Root>
  )
}
