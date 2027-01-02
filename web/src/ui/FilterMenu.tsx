import { DropdownMenu } from 'radix-ui'
import type { ReactNode } from 'react'
import { Button } from './Button'
import type { FilterOption } from './FilterPicker'
import { filterName } from './filterName'
import { keepMovedFocus } from './focus'
import { CheckIcon, ChevronRightIcon } from './icons'
import menu from './menu.module.css'
import styles from './FilterMenu.module.css'

/** One filter: its name, its choices and the values that are on. */
export type Filter<Key extends string = string> = { key: Key; name: string; options: FilterOption[]; chosen: string[] }

/**
 * The computer's Filter button (DESIGN, Filter / sort / group): a menu with a
 * submenu of check rows per filter. Choosing leaves the menu open, for the next
 * one. `count`: how many are on. `children`: what the button shows.
 */
export function FilterMenu<Key extends string>({ filters, count, onToggle, onClear, testId = 'filter', align = 'start', children }: {
  filters: Filter<Key>[]
  count: number
  onToggle: (key: Key, value: string) => void
  /** With it, "Clear filters" ends the menu while any is on. */
  onClear?: () => void
  testId?: string
  align?: 'start' | 'end'
  children: ReactNode
}) {
  return (
    <DropdownMenu.Root>
      <DropdownMenu.Trigger asChild>
        <Button data-testid={`${testId}-button`} on={count > 0} aria-label={filterName(count)}>
          {children}
        </Button>
      </DropdownMenu.Trigger>
      <DropdownMenu.Portal>
        <DropdownMenu.Content className={`${menu.popup} ${styles.filterMenu}`} align={align} sideOffset={4} data-testid={`${testId}-menu`} onCloseAutoFocus={keepMovedFocus}>
          {filters.map((f) => (
            <DropdownMenu.Sub key={f.key}>
              <DropdownMenu.SubTrigger className={`${menu.menuItem} ${styles.subTrigger}`} data-testid={`${testId}-${f.key}`}>
                <span>{f.name}</span>
                {f.chosen.length > 0 && <span className={`${menu.menuCount} ${styles.subCount}`}>{f.chosen.length}</span>}
                <ChevronRightIcon size={14} />
              </DropdownMenu.SubTrigger>
              <DropdownMenu.Portal>
                <DropdownMenu.SubContent className={`${menu.popup} ${styles.filterMenu}`} sideOffset={4} collisionPadding={8} data-testid={`${testId}-${f.key}-menu`}>
                  <DropdownMenu.Label className={menu.menuLabel}>{f.name}</DropdownMenu.Label>
                  {f.options.map((o) => (
                    <DropdownMenu.CheckboxItem
                      key={o.value}
                      className={`${menu.menuItem} ${menu.choiceItem}`}
                      checked={f.chosen.includes(o.value)}
                      onSelect={(e) => e.preventDefault()}
                      onCheckedChange={() => onToggle(f.key, o.value)}
                    >
                      {o.icon}
                      <span>{o.name}</span>
                      <DropdownMenu.ItemIndicator className={menu.choiceCheck}>
                        <CheckIcon size={14} />
                      </DropdownMenu.ItemIndicator>
                    </DropdownMenu.CheckboxItem>
                  ))}
                </DropdownMenu.SubContent>
              </DropdownMenu.Portal>
            </DropdownMenu.Sub>
          ))}
          {onClear && count > 0 && (
            <>
              <DropdownMenu.Separator className={menu.separator} />
              <DropdownMenu.Item className={menu.menuItem} onSelect={onClear} data-testid={`${testId}-clear`}>
                Clear filters
              </DropdownMenu.Item>
            </>
          )}
        </DropdownMenu.Content>
      </DropdownMenu.Portal>
    </DropdownMenu.Root>
  )
}
