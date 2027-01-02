import { useRef, useState } from 'react'
import type { ActivityEntryJSON } from '../../data/client'
import { BottomSheet } from '../../ui/BottomSheet'
import { Button, IconButton } from '../../ui/Button'
import { buttonLook } from '../../ui/buttonLook'
import { classes } from '../../ui/classes'
import { FilterChip } from '../../ui/FilterChip'
import { FilterMenu, type Filter } from '../../ui/FilterMenu'
import { filterName } from '../../ui/filterName'
import { FilterIcon } from '../../ui/icons'
import { PickerMenu } from '../../ui/PickerMenu'
import { useIsPhone } from '../../ui/useIsPhone'
import { toggled, useFilters, type ActivityChoice, type ActivityFilterKey } from './filters'
import styles from './ActivityFilters.module.css'

type Props = {
  choice: ActivityChoice
  onChoice: (choice: ActivityChoice) => void
  /** What is loaded: it names the people and clients to choose from. */
  entries: ActivityEntryJSON[]
  /** In the screen's header, and not in the panel. On the phone that has the button alone (ActivityChips). */
  inStrip?: boolean
}

/**
 * Activity's filters (FEN-306): one Filter button, a menu on the computer and a
 * sheet on the phone, and a chip for each filter that is on, which takes it off.
 */
export function ActivityFilters({ choice, onChoice, entries, inStrip = false }: Props) {
  const phone = useIsPhone()
  const filters = useFilters(choice, entries)
  const on = filters.filter((f) => f.chosen.length)
  const clear = () => onChoice({})
  const toggle = (key: ActivityFilterKey, value: string) => onChoice(toggled(choice, key, value))
  const button = phone ? (
    <PhoneFilter filters={filters} count={on.length} onToggle={toggle} onClear={clear} />
  ) : (
    <FilterMenu filters={filters} count={on.length} onToggle={toggle} onClear={clear} testId="activity-filter" align={inStrip ? 'end' : 'start'}>
      <FilterIcon size={14} /> Filter
    </FilterMenu>
  )
  const chips = <ActivityChips choice={choice} onChoice={onChoice} entries={entries} />
  return (
    <div className={styles.filters} role="group" aria-label="Filters">
      {/* The strip ends with the button. */}
      {inStrip ? <>{!phone && chips}{button}</> : <>{button}{chips}</>}
    </div>
  )
}

/** A chip for each filter that is on, which takes it off. On the phone's screen they stand under the header. */
export function ActivityChips({ choice, onChoice, entries }: Omit<Props, 'inStrip'>) {
  const root = useRef<HTMLDivElement>(null)
  const on = useFilters(choice, entries).filter((f) => f.chosen.length)
  if (!on.length) return null
  const remove = (key: ActivityFilterKey, value: string) => {
    onChoice(toggled(choice, key, value))
    // The chip goes: focus stays with the filters. Their button is beside the chips, or in the header.
    const near = root.current?.closest('[role="group"]') ?? document
    near.querySelector<HTMLElement>('[data-testid="activity-filter-button"]')?.focus()
  }
  return (
    <div className={styles.chips} ref={root}>
      {on.map(({ key, name, options, chosen: [value] }) => {
        // A shared address may name someone or something this reader doesn't see.
        const words = options.find((o) => o.value === value)?.name ?? name
        return <FilterChip key={key} label={`Remove filter: ${name}, ${words}`} name={words} onRemove={() => remove(key, value)} data-testid={`activity-chip-${key}`} />
      })}
    </div>
  )
}

/** The phone's Filter button and its sheet: the filters one under the other, each with a menu over the sheet (FEN-280). */
function PhoneFilter({ filters, count, onToggle, onClear }: {
  filters: Filter<ActivityFilterKey>[]
  count: number
  onToggle: (key: ActivityFilterKey, value: string) => void
  onClear: () => void
}) {
  const [open, setOpen] = useState(false)
  const button = useRef<HTMLButtonElement>(null)
  return (
    <>
      <IconButton ref={button} aria-label={filterName(count)} aria-haspopup="dialog" on={count > 0} onClick={() => setOpen(true)} data-testid="activity-filter-button">
        <FilterIcon size={18} />
      </IconButton>
      {open && (
        <BottomSheet title="Filter" testId="activity-filter-sheet" onClose={() => setOpen(false)} returnFocus={() => button.current?.focus()}>
          <div className={styles.sheet}>
            {filters.map(({ key, name, options, chosen: [current = ''] }) => (
              <PickerMenu
                key={key}
                label={name}
                testId={`activity-filter-${key}-menu`}
                options={[{ value: '', name: 'Any' }, ...options]}
                current={current}
                onChoose={(value) => onToggle(key, value || current)}
                triggerProps={{
                  className: classes(buttonLook(), styles.filter),
                  'data-testid': `activity-filter-${key}`,
                  'data-on': current ? '' : undefined,
                }}
              >
                <span>{name}</span>
                <span className={styles.value}>{options.find((o) => o.value === current)?.name ?? 'Any'}</span>
              </PickerMenu>
            ))}
            <div className={styles.ends}>
              {count > 0 && (
                <Button kind="quiet" onClick={onClear} data-testid="activity-filter-clear">
                  Clear filters
                </Button>
              )}
              <Button className={styles.done} onClick={() => setOpen(false)}>
                Done
              </Button>
            </div>
          </div>
        </BottomSheet>
      )}
    </>
  )
}
