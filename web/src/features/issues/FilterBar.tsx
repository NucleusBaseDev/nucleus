import type { ProjectRow } from '../../data/issues'
import { clearFilters, FILTER_KEYS, FILTER_NAME, filterCount, type FilterKey, type ListView } from '../../data/issueView'
import { Button } from '../../ui/Button'
import { FilterMenu } from '../../ui/FilterMenu'
import { MenuIcon, TrackIcon } from '../../ui/icons'
import { Segmented } from '../../ui/Segmented'
import { useIsPhone } from '../../ui/useIsPhone'
import { FilterLabel } from './FilterButtons'
import { filterOptions } from './filterOptions'
import { PhoneFilters } from './PhoneFilters'
import type { ListMode } from './route'
import { GroupMenu, SortMenu } from './ViewMenus'
import styles from './FilterBar.module.css'

/**
 * The list and board's view controls (DESIGN Board & list → Filter / sort /
 * group; EXPERIENCE Filter / sort / group): the Board/List segment, a
 * Filter button opening a menu of checkable rows per attribute (a count pill
 * and Clear while any is on), and the Sort and Group menus. The phone has the
 * segment and the Filter button only, whose sheet holds the rest. They stand in
 * the screen's header; the title filter is in the row below it.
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
    <div className={styles.filterBar} role="group" aria-label="View" data-wraps-early={filterCount(view) ? 'filtered' : ''}>
      <Segmented label="Show issues as" value={mode} segments={MODES} onChange={onMode} testId="view-switch" />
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
          <ProjectFilterMenu view={view} project={project} onView={onView} onToggle={toggle} />
          <SortMenu view={view} onView={onView} />
          <GroupMenu view={view} onView={onView} fold={mode === 'list' && view.group !== 'none' ? { allFolded, onToggleAll } : undefined} />
        </>
      )}
    </div>
  )
}

/** The desktop's Filter button with its menu, and Clear while any is on. */
function ProjectFilterMenu({ view, project, onView, onToggle }: {
  view: ListView
  project: ProjectRow
  onView: (v: ListView) => void
  onToggle: (key: FilterKey, value: string) => void
}) {
  const count = filterCount(view)
  return (
    <>
      <FilterMenu filters={FILTER_KEYS.map((key) => ({ key, name: FILTER_NAME[key], options: filterOptions(key, project, view[key]), chosen: view[key] }))} count={count} onToggle={onToggle}>
        <FilterLabel count={count} />
      </FilterMenu>
      {count > 0 && (
        <Button kind="quiet" data-testid="filter-clear" onClick={() => onView(clearFilters(view))}>
          Clear
        </Button>
      )}
    </>
  )
}

const MODES = [
  { value: 'board', label: 'Board', icon: <TrackIcon size={14} /> },
  { value: 'list', label: 'List', icon: <MenuIcon size={14} /> },
] as const
