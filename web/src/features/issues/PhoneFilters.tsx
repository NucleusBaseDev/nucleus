import { Dialog } from 'radix-ui'
import { useId, useRef } from 'react'
import type { ProjectRow } from '../../data/issues'
import { clearFilters, FILTER_KEYS, FILTER_NAME, filterCount, type FilterKey, type ListView } from '../../data/issueView'
import { Button, IconButton } from '../../ui/Button'
import { CheckIcon, CloseIcon } from '../../ui/icons'
import { FilterLabel, FoldAllButton } from './FilterButtons'
import { filterOptions } from './filterOptions'
import { TitleFilter } from './TitleFilter'
import { GroupMenu, SortMenu } from './ViewMenus'
import dialog from '../../ui/dialog.module.css'
import menu from '../../ui/menu.module.css'
import styles from './PhoneFilters.module.css'

/**
 * The phone's Filter button (FEN-258): a sheet with everything the desktop
 * toolbar has beside the Board/List switch, and beside the button what is on.
 * `onToggleAll` folds or unfolds every group of the list; left out on the board.
 */
export function PhoneFilters({ view, project, onView, onToggle, allFolded, onToggleAll }: {
  view: ListView
  project: ProjectRow
  onView: (v: ListView) => void
  onToggle: (key: FilterKey, value: string) => void
  allFolded: boolean
  onToggleAll?: () => void
}) {
  const count = filterCount(view)
  const trigger = useRef<HTMLButtonElement>(null)
  const title = useRef<HTMLHeadingElement>(null)
  const q = view.q.trim()
  // The button that was pressed goes away with the filter: focus stays on the bar.
  const clear = (v: ListView) => {
    onView(v)
    trigger.current?.focus()
  }
  return (
    <>
      <Dialog.Root>
        <Dialog.Trigger asChild>
          <Button ref={trigger} data-testid="filter-button" on={count > 0} aria-label={count ? `Filter, ${count} on` : 'Filter'}>
            <FilterLabel count={count} />
          </Button>
        </Dialog.Trigger>
        <Dialog.Portal>
          <Dialog.Overlay className={dialog.scrim} />
          <Dialog.Content
            className={styles.sheet}
            aria-describedby={undefined}
            data-testid="filter-menu"
            // Not the text field, which would bring up the keyboard over the sheet.
            onOpenAutoFocus={(e) => {
              e.preventDefault()
              title.current?.focus()
            }}
            // Esc clears the title text first, as on the desktop.
            onEscapeKeyDown={(e) => {
              if (e.target instanceof HTMLInputElement && e.target.value) e.preventDefault()
            }}
          >
            <div className={dialog.dialogHead}>
              <Dialog.Title className={dialog.dialogTitle} ref={title} tabIndex={-1}>
                Filter, sort and group
              </Dialog.Title>
              <Dialog.Close asChild>
                <IconButton aria-label="Close">
                  <CloseIcon size={18} />
                </IconButton>
              </Dialog.Close>
            </div>
            <TitleFilter value={view.q} onChange={(text) => onView({ ...view, q: text })} sendOnBlur />
            <div className={styles.arrange}>
              <SortMenu view={view} onView={onView} />
              <GroupMenu view={view} onView={onView} />
              {onToggleAll && <FoldAllButton allFolded={allFolded} onToggleAll={onToggleAll} />}
            </div>
            <div data-menu="sheet">
              {FILTER_KEYS.map((key) => (
                <FilterGroup key={key} filterKey={key} project={project} chosen={view[key]} onToggle={(value) => onToggle(key, value)} />
              ))}
            </div>
          </Dialog.Content>
        </Dialog.Portal>
      </Dialog.Root>
      {count > 0 && (
        <Button kind="quiet" data-testid="filter-clear" onClick={() => clear(clearFilters(view))}>
          Clear
        </Button>
      )}
      {q && (
        <button type="button" className={styles.titleChip} aria-label={`Clear title filter: ${q}`} data-testid="filter-text-chip" onClick={() => clear({ ...view, q: '' })}>
          <span>Title: {q}</span>
          <CloseIcon size={14} />
        </button>
      )}
    </>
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
