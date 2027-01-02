import type { ReactNode } from 'react'
import type { StatusJSON } from '../data/client'
import { orderStatuses } from '../data/issues'
import { StatusIcon } from './StatusIcon'
import { statusLook } from './statusLook'
import { PickerMenu, type PickerTriggerProps } from './PickerMenu'

/**
 * The status picker (EXPERIENCE Menus): the project's statuses in list
 * order, the current one checked; choosing one, or pressing its number, runs
 * onChoose. On the phone it is a bottom sheet. The trigger is the child (a button).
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
  triggerProps: PickerTriggerProps
}) {
  return (
    <PickerMenu
      label="Status"
      testId="status-menu"
      options={orderStatuses(statuses).map((s) => ({ value: s.id, name: s.name, icon: <StatusIcon {...statusLook(s, statuses)} label={null} /> }))}
      current={current}
      onChoose={(id) => {
        const s = statuses.find((x) => x.id === id)
        if (s) onChoose(s)
      }}
      open={open}
      onOpenChange={onOpenChange}
      align={align}
      triggerProps={triggerProps}
      numbered
      sheet
    >
      {children}
    </PickerMenu>
  )
}
