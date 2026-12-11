import { DropdownMenu } from 'radix-ui'
import type { ComponentPropsWithoutRef, ReactNode } from 'react'
import { CheckIcon } from '../../ui/icons'

/** One choice of a picker: its value, words and icon. */
export type PickerOption = { value: string; name: string; icon?: ReactNode }

export type PickerTriggerProps = ComponentPropsWithoutRef<typeof DropdownMenu.Trigger> & {
  'data-category'?: string
  'data-celebrate'?: string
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
  className = '',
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
  className?: string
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
        <DropdownMenu.Content className={`menu picker-menu ${className}`} align={align} sideOffset={4} data-testid={testId} onCloseAutoFocus={onCloseAutoFocus}>
          <DropdownMenu.Label className="menu-label">{label}</DropdownMenu.Label>
          <DropdownMenu.RadioGroup
            value={current}
            onValueChange={(value) => {
              if (value !== current) onChoose(value)
            }}
          >
            {options.map((o) => (
              <DropdownMenu.RadioItem key={o.value} value={o.value} className="menu-item picker-item">
                {o.icon}
                <span>{o.name}</span>
                <DropdownMenu.ItemIndicator className="picker-item-check">
                  <CheckIcon size={14} />
                </DropdownMenu.ItemIndicator>
              </DropdownMenu.RadioItem>
            ))}
          </DropdownMenu.RadioGroup>
        </DropdownMenu.Content>
      </DropdownMenu.Portal>
    </DropdownMenu.Root>
  )
}
