import { useId, useState, type RefObject } from 'react'
import type { ProjectRow } from '../../data/issues'
import { clearFilters, FILTER_KEYS, FILTER_NAME, filterCount, type FilterKey, type ListView } from '../../data/issueView'
import { BottomSheet } from '../../ui/BottomSheet'
import { Button, IconButton } from '../../ui/Button'
import { FilterChip } from '../../ui/FilterChip'
import { filterName } from '../../ui/filterName'
import { CheckIcon, FilterIcon } from '../../ui/icons'
import { filterOptions } from './filterOptions'
import { TitleFilter } from './TitleFilter'
import { toggledView } from './toggledView'
import menu from '../../ui/menu.module.css'
import styles from './PhoneFilters.module.css'

type Props = {
  view: ListView
  project: ProjectRow
  onView: (v: ListView) => void
  /** The Filter button. */
  button: RefObject<HTMLButtonElement | null>
}

/** The phone's Filter button (FEN-258): a sheet with the title filter and every filter's choices. What is on shows under the header (ActiveFilters). */
export function PhoneFilters({ view, project, onView, button }: Props) {
  const count = filterCount(view)
  const [open, setOpen] = useState(false)
  return (
    <>
      <IconButton ref={button} aria-label={filterName(count)} aria-haspopup="dialog" on={count > 0} onClick={() => setOpen(true)} data-testid="filter-button">
        <FilterIcon size={20} />
      </IconButton>
      {open && (
        <BottomSheet title="Filter" titled testId="filter-menu" onClose={() => setOpen(false)} returnFocus={() => button.current?.focus()}>
          <TitleFilter value={view.q} onChange={(text) => onView({ ...view, q: text })} sendOnBlur />
          <div data-menu="sheet">
            {FILTER_KEYS.map((key) => (
              <FilterGroup key={key} filterKey={key} project={project} chosen={view[key]} onToggle={(value) => onView(toggledView(view, key, value))} />
            ))}
          </div>
        </BottomSheet>
      )}
    </>
  )
}

/** The phone's filters that are on, under the header: each chip takes one off, and Clear all of them. The button that was pressed goes with them: the focus goes to Filter. */
export function ActiveFilters({ view, project, onView, button }: Props) {
  if (!filterCount(view)) return null
  const q = view.q.trim()
  const change = (v: ListView) => {
    onView(v)
    button.current?.focus()
  }
  return (
    <div className={styles.active} role="group" aria-label="Active filters">
      {q && <FilterChip label={`Clear title filter: ${q}`} name={`Title: ${q}`} onRemove={() => change({ ...view, q: '' })} data-testid="filter-text-chip" />}
      {FILTER_KEYS.flatMap((key) => view[key].map((value) => {
        const name = filterOptions(key, project, view[key]).find((o) => o.value === value)?.name ?? FILTER_NAME[key]
        return <FilterChip key={`${key} ${value}`} label={`Remove filter: ${FILTER_NAME[key]}, ${name}`} name={name} onRemove={() => change(toggledView(view, key, value))} data-testid="filter-chip" />
      }))}
      <Button kind="quiet" size="small" onClick={() => change(clearFilters(view))} data-testid="filter-clear">
        Clear
      </Button>
    </div>
  )
}

/** One filter's choices, as check rows under its name. */
function FilterGroup({ filterKey, project, chosen, onToggle }: { filterKey: FilterKey; project: ProjectRow; chosen: string[]; onToggle: (value: string) => void }) {
  const id = useId()
  return (
    <div role="group" aria-labelledby={id} data-testid={`filter-${filterKey}-menu`}>
      <h3 className={`${menu.menuLabel} ${styles.groupName}`} id={id}>{FILTER_NAME[filterKey]}</h3>
      {filterOptions(filterKey, project, chosen).map((o) => {
        const on = chosen.includes(o.value)
        return (
          <button key={o.value} type="button" role="checkbox" aria-checked={on} className={`${menu.menuItem} ${menu.menuButton}`} onClick={() => onToggle(o.value)}>
            {o.icon}
            <span>{o.name}</span>
            {on && (
              <span className={menu.choiceCheck}>
                <CheckIcon size={14} />
              </span>
            )}
          </button>
        )
      })}
    </div>
  )
}
