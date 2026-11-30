import { DropdownMenu } from 'radix-ui'
import type { ComponentPropsWithoutRef, ReactNode } from 'react'
import type { StatusJSON } from '../../data/client'
import { orderStatuses } from '../../data/issues'
import { CheckIcon } from '../../ui/icons'
import { StatusIcon } from '../../ui/StatusIcon'

/**
 * The status picker (EXPERIENCE Menus): the project's statuses in list
 * order, the current one checked; choosing one runs onChoose. The trigger
 * is the child (a button).
 */
export function StatusMenu({
  statuses,
  current,
  onChoose,
  open,
  onOpenChange,
  children,
  align = 'start',
  triggerProps,
}: {
  statuses: StatusJSON[]
  current: string
  onChoose: (s: StatusJSON) => void
  open?: boolean
  onOpenChange?: (open: boolean) => void
  children: ReactNode
  align?: 'start' | 'end'
  triggerProps: ComponentPropsWithoutRef<typeof DropdownMenu.Trigger> & { 'data-category'?: string; 'data-celebrate'?: string; 'data-testid'?: string }
}) {
  return (
    <DropdownMenu.Root open={open} onOpenChange={onOpenChange}>
      <DropdownMenu.Trigger {...triggerProps}>{children}</DropdownMenu.Trigger>
      <DropdownMenu.Portal>
        <DropdownMenu.Content className="menu status-menu" align={align} sideOffset={4} data-testid="status-menu">
          <DropdownMenu.Label className="menu-label">Status</DropdownMenu.Label>
          <DropdownMenu.RadioGroup
            value={current}
            onValueChange={(id) => {
              const s = statuses.find((x) => x.id === id)
              if (s && s.id !== current) onChoose(s)
            }}
          >
            {orderStatuses(statuses).map((s) => (
              <DropdownMenu.RadioItem key={s.id} value={s.id} className="menu-item status-item">
                <StatusIcon category={s.category} label={null} />
                <span>{s.name}</span>
                <DropdownMenu.ItemIndicator className="status-item-check">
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
