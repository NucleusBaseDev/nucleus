import { DropdownMenu } from 'radix-ui'
import type { ReactNode } from 'react'
import { defaultDir, GROUP_FIELDS, GROUP_NAME, SORT_FIELDS, SORT_NAME, type GroupField, type ListView, type SortField } from '../../data/issueView'
import { classes } from '../../ui/classes'
import { keepMovedFocus } from '../../ui/focus'
import { CheckIcon, ChevronDownIcon } from '../../ui/icons'
import type { Option } from './filterOptions'
import menu from '../../ui/menu.module.css'
import button from '../../ui/button.module.css'
import styles from './ViewMenus.module.css'

type ViewMenuProps = { view: ListView; onView: (v: ListView) => void; className?: string }

/** The Sort button and its menu; a field other than Manual also has a direction. */
export function SortMenu({ view, onView, className }: ViewMenuProps) {
  const manual = view.sort === 'manual'
  return (
    <ChoiceMenu
      label="Sort"
      className={className}
      testId="sort"
      value={view.sort}
      options={SORT_FIELDS.map((f) => ({ value: f, name: SORT_NAME[f] }))}
      onChoose={(f) => onView({ ...view, sort: f as SortField, dir: defaultDir(f as SortField) })}
      shown={manual ? SORT_NAME.manual : `${SORT_NAME[view.sort]} ${view.dir === 'asc' ? '↑' : '↓'}`}
      spoken={manual ? `Sort: ${SORT_NAME.manual}` : `Sort: ${SORT_NAME[view.sort]}, ${view.dir === 'asc' ? 'ascending' : 'descending'}`}
      extra={!manual && (
        <>
          <DropdownMenu.Separator className={menu.separator} />
          <DropdownMenu.RadioGroup value={view.dir} onValueChange={(d) => onView({ ...view, dir: d as 'asc' | 'desc' })}>
            {(['asc', 'desc'] as const).map((d) => (
              <DropdownMenu.RadioItem key={d} value={d} className={`${menu.menuItem} ${menu.choiceItem}`}>
                <span>{d === 'asc' ? 'Ascending' : 'Descending'}</span>
                <DropdownMenu.ItemIndicator className={menu.choiceCheck}>
                  <CheckIcon size={14} />
                </DropdownMenu.ItemIndicator>
              </DropdownMenu.RadioItem>
            ))}
          </DropdownMenu.RadioGroup>
        </>
      )}
    />
  )
}

/** The Group button and its menu. */
export function GroupMenu({ view, onView, className }: ViewMenuProps) {
  return (
    <ChoiceMenu
      label="Group"
      className={className}
      testId="group"
      value={view.group}
      options={GROUP_FIELDS.map((g) => ({ value: g, name: GROUP_NAME[g] }))}
      onChoose={(g) => onView({ ...view, group: g as GroupField })}
      shown={GROUP_NAME[view.group]}
      spoken={`Group: ${GROUP_NAME[view.group]}`}
    />
  )
}

/** A ghost button opening a radio menu (sort, group). */
function ChoiceMenu({ label, className, testId, value, options, onChoose, shown, spoken, extra }: {
  label: string
  className?: string
  testId: string
  value: string
  options: Option[]
  onChoose: (value: string) => void
  shown: string
  spoken: string
  extra?: ReactNode
}) {
  return (
    <DropdownMenu.Root>
      <DropdownMenu.Trigger className={classes(button.ghostButton, className)} data-testid={`${testId}-button`} aria-label={spoken}>
        <span className={styles.choiceLabel}>{label}</span> <b className={styles.shownChoice}>{shown}</b>
        <ChevronDownIcon size={12} />
      </DropdownMenu.Trigger>
      <DropdownMenu.Portal>
        <DropdownMenu.Content className={`${menu.popup} ${styles.menu}`} align="start" sideOffset={4} data-testid={`${testId}-menu`} onCloseAutoFocus={keepMovedFocus}>
          <DropdownMenu.Label className={menu.menuLabel}>{label}</DropdownMenu.Label>
          <DropdownMenu.RadioGroup value={value} onValueChange={(v) => v !== value && onChoose(v)}>
            {options.map((o) => (
              <DropdownMenu.RadioItem key={o.value} value={o.value} className={`${menu.menuItem} ${menu.choiceItem}`}>
                <span>{o.name}</span>
                <DropdownMenu.ItemIndicator className={menu.choiceCheck}>
                  <CheckIcon size={14} />
                </DropdownMenu.ItemIndicator>
              </DropdownMenu.RadioItem>
            ))}
          </DropdownMenu.RadioGroup>
          {extra}
        </DropdownMenu.Content>
      </DropdownMenu.Portal>
    </DropdownMenu.Root>
  )
}
