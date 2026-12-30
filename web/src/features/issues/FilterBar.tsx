import { DropdownMenu } from 'radix-ui'
import type { KeyboardEvent } from 'react'
import type { ProjectRow } from '../../data/issues'
import { clearFilters, FILTER_KEYS, FILTER_NAME, filterCount, type FilterKey, type ListView } from '../../data/issueView'
import { keepMovedFocus } from '../../ui/focus'
import { CheckIcon, ChevronRightIcon, MenuIcon, TrackIcon } from '../../ui/icons'
import { useIsPhone } from '../../ui/useIsPhone'
import { FilterLabel, FoldAllButton } from './FilterButtons'
import { filterOptions } from './filterOptions'
import { PhoneFilters } from './PhoneFilters'
import type { ListMode } from './route'
import { TitleFilter } from './TitleFilter'
import { GroupMenu, SortMenu } from './ViewMenus'
import menu from '../../ui/menu.module.css'
import button from '../../ui/button.module.css'
import styles from './FilterBar.module.css'
import viewSwitch from '../../ui/viewSwitch.module.css'

/**
 * The list and board's view controls (DESIGN Board & list → Filter / sort /
 * group; EXPERIENCE Filter / sort / group): the Board/List segment, a ghost
 * Filter button opening a menu of checkable rows per attribute (a count pill
 * and Clear while any is on), Sort and Group menus, and the title filter,
 * which follows typing. The phone has the segment and the Filter button only,
 * whose sheet holds the rest.
 */
export function FilterBar({ view, project, mode, onView, onMode, allFolded, onToggleAll }: {
  view: ListView
  project: ProjectRow
  mode: ListMode
  allFolded: boolean
  onToggleAll?: () => void
  onView: (v: ListView) => void
  onMode: (m: ListMode) => void
}) {
  const phone = useIsPhone()
  const toggle = (key: FilterKey, value: string) => {
    const on = view[key].includes(value)
    onView({ ...view, [key]: on ? view[key].filter((x) => x !== value) : [...view[key], value] })
  }
  return (
    <div className={styles.filterBar} role="group" aria-label="View">
      <ModeSwitch mode={mode} onMode={onMode} />
      {phone ? (
        <PhoneFilters
          view={view}
          project={project}
          onView={onView}
          onToggle={toggle}
          allFolded={allFolded}
          onToggleAll={mode === 'list' && view.group !== 'none' ? onToggleAll : undefined}
        />
      ) : (
        <>
          <FilterMenu view={view} project={project} onView={onView} onToggle={toggle} />
          <SortMenu view={view} onView={onView} className={styles.control} />
          <GroupMenu view={view} onView={onView} className={styles.control} />
          <TitleFilter value={view.q} onChange={(q) => onView({ ...view, q })} className={styles.titleFilter} />
          {view.group !== 'none' && <FoldAllButton allFolded={allFolded} onToggleAll={onToggleAll} className={`${styles.control} ${styles.toggleAll}`} />}
        </>
      )}
    </div>
  )
}

/** The desktop's Filter button, its menu with a submenu per filter, and Clear while any is on. */
function FilterMenu({ view, project, onView, onToggle }: {
  view: ListView
  project: ProjectRow
  onView: (v: ListView) => void
  onToggle: (key: FilterKey, value: string) => void
}) {
  const count = filterCount(view)
  return (
    <>
      <DropdownMenu.Root>
        <DropdownMenu.Trigger className={`${button.ghostButton} ${styles.control}`} data-testid="filter-button" data-on={count ? '' : undefined} aria-label={count ? `Filter, ${count} on` : 'Filter'}>
          <FilterLabel count={count} />
        </DropdownMenu.Trigger>
        <DropdownMenu.Portal>
          <DropdownMenu.Content className={`${menu.popup} ${styles.filterMenu}`} align="start" sideOffset={4} data-testid="filter-menu" onCloseAutoFocus={keepMovedFocus}>
            {FILTER_KEYS.map((key) => {
              const on = view[key].length
              return (
                <DropdownMenu.Sub key={key}>
                  <DropdownMenu.SubTrigger className={`${menu.menuItem} ${styles.subTrigger}`} data-testid={`filter-${key}`}>
                    <span>{FILTER_NAME[key]}</span>
                    {on > 0 && <span className={`${menu.menuCount} ${styles.subCount}`}>{on}</span>}
                    <ChevronRightIcon size={14} />
                  </DropdownMenu.SubTrigger>
                  <DropdownMenu.Portal>
                    <DropdownMenu.SubContent className={`${menu.popup} ${styles.filterMenu}`} sideOffset={4} collisionPadding={8} data-testid={`filter-${key}-menu`}>
                      <DropdownMenu.Label className={menu.menuLabel}>{FILTER_NAME[key]}</DropdownMenu.Label>
                      {filterOptions(key, project).map((o) => (
                        <DropdownMenu.CheckboxItem
                          key={o.value}
                          className={`${menu.menuItem} ${menu.choiceItem}`}
                          checked={view[key].includes(o.value)}
                          onSelect={(e) => e.preventDefault()}
                          onCheckedChange={() => onToggle(key, o.value)}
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
              )
            })}
          </DropdownMenu.Content>
        </DropdownMenu.Portal>
      </DropdownMenu.Root>
      {count > 0 && (
        <button type="button" className={`${button.textButton} ${styles.control}`} data-testid="filter-clear" onClick={() => onView(clearFilters(view))}>
          Clear
        </button>
      )}
    </>
  )
}

/** The Board / List segmented control: a radio group with one tab stop; arrows move the choice. */
function ModeSwitch({ mode, onMode }: { mode: ListMode; onMode: (m: ListMode) => void }) {
  const onKey = (e: KeyboardEvent<HTMLDivElement>) => {
    if (!['ArrowRight', 'ArrowDown', 'ArrowLeft', 'ArrowUp'].includes(e.key)) return
    e.preventDefault()
    const next = mode === 'board' ? 'list' : 'board'
    onMode(next)
    e.currentTarget.querySelector<HTMLButtonElement>(`[data-value="${next}"]`)?.focus()
  }
  return (
    <div className={`${viewSwitch.viewSwitch} ${styles.modeSwitch}`} role="radiogroup" aria-label="Show issues as" onKeyDown={onKey} data-testid="view-switch">
      {(['board', 'list'] as const).map((m) => (
        <button key={m} type="button" role="radio" aria-checked={mode === m} tabIndex={mode === m ? 0 : -1} data-value={m} onClick={() => onMode(m)}>
          {m === 'board' ? <TrackIcon size={14} /> : <MenuIcon size={14} />}
          {m === 'board' ? 'Board' : 'List'}
        </button>
      ))}
    </div>
  )
}
