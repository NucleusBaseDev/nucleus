import type { RefObject } from 'react'
import type { ProjectRow } from '../../data/issues'
import { clearFilters, FILTER_KEYS, FILTER_NAME, filterCount, type FilterKey, type ListView } from '../../data/issueView'
import { Button, IconButton } from '../../ui/Button'
import { FilterMenu } from '../../ui/FilterMenu'
import { ListIcon, MenuIcon, TrackIcon } from '../../ui/icons'
import { Segmented } from '../../ui/Segmented'
import { useIsPhone } from '../../ui/useIsPhone'
import { useIsTablet } from '../../ui/useIsTablet'
import { FilterLabel } from './FilterButtons'
import { filterOptions } from './filterOptions'
import { PhoneFilters } from './PhoneFilters'
import type { ListMode } from './route'
import { toggledView } from './toggledView'
import { GroupMenu, SortMenu } from './ViewMenus'
import { ViewMoreMenu } from './ViewMoreMenu'
import styles from './FilterBar.module.css'

/**
 * The list and board's view controls (DESIGN Board & list → Filter / sort /
 * group; EXPERIENCE Filter / sort / group): the Board/List segment, a
 * Filter button opening a menu of checkable rows per attribute (a count pill
 * and Clear while any is on), and the Sort and Group menus. They stand in
 * the screen's header; the title filter is in the row below it. The phone has
 * three icon buttons: to the other view, Filter, and "⋯" with Sort and Group.
 * On a tablet those two are in "⋯" as well.
 */
export function FilterBar({ view, project, mode, onView, onMode, allFolded, onToggleAll, filterButton }: {
  view: ListView
  project: ProjectRow
  mode: ListMode
  allFolded: boolean
  onToggleAll?: () => void
  onView: (v: ListView) => void
  onMode: (m: ListMode) => void
  /** Given the phone's Filter button. */
  filterButton: RefObject<HTMLButtonElement | null>
}) {
  const phone = useIsPhone()
  const tablet = useIsTablet()
  const other = mode === 'board' ? 'list' : 'board'
  const fold = mode === 'list' && view.group !== 'none'
  const more = <ViewMoreMenu view={view} onView={onView} allFolded={allFolded} onToggleAll={fold ? onToggleAll : undefined} />
  if (phone) {
    return (
      <>
        <IconButton aria-label={`Show as ${other}`} onClick={() => onMode(other)} data-testid="view-switch">
          {other === 'board' ? <TrackIcon size={20} /> : <ListIcon size={20} />}
        </IconButton>
        <PhoneFilters view={view} project={project} onView={onView} button={filterButton} />
        {more}
      </>
    )
  }
  return (
    <div className={styles.filterBar} role="group" aria-label="View" data-wraps-early={tablet ? (filterCount(view) ? 'late' : undefined) : filterCount(view) ? 'filtered' : ''}>
      <Segmented label="Show issues as" value={mode} segments={MODES} onChange={onMode} testId="view-switch" />
      <ProjectFilterMenu view={view} project={project} onView={onView} onToggle={(key, value) => onView(toggledView(view, key, value))} />
      {tablet ? more : (
        <>
          <SortMenu view={view} onView={onView} />
          <GroupMenu view={view} onView={onView} fold={fold ? { allFolded, onToggleAll } : undefined} />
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
