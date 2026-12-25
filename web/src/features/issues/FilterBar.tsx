import { DropdownMenu } from 'radix-ui'
import { useEffect, useRef, useState, type KeyboardEvent, type ReactNode } from 'react'
import { PRIORITY_NAME } from '../../data/client'
import type { ProjectRow } from '../../data/issues'
import {
  clearFilters,
  defaultDir,
  DUE_FILTERS,
  DUE_NAME,
  FILTER_KEYS,
  FILTER_NAME,
  filterCount,
  GROUP_FIELDS,
  GROUP_NAME,
  NONE,
  orderStatuses,
  orderTypes,
  PRIORITY_GROUPS,
  SORT_FIELDS,
  SORT_NAME,
  type FilterKey,
  type GroupField,
  type ListView,
  type SortField,
} from '../../data/issueView'
import { keepMovedFocus } from '../../ui/focus'
import { CheckIcon, ChevronDownIcon, ChevronRightIcon, CollapseAllIcon, ExpandAllIcon, FilterIcon, MenuIcon, TrackIcon } from '../../ui/icons'
import { PriorityIcon } from '../../ui/PriorityIcon'
import { StatusIcon } from '../../ui/StatusIcon'
import { useIsPhone } from '../../ui/useIsPhone'
import { LabelDot } from '../../ui/LabelDot'
import { Avatar } from './IssueAtoms'
import type { ListMode } from './route'
import menu from '../../ui/menu.module.css'
import button from '../../ui/button.module.css'
import field from '../../ui/field.module.css'
import styles from './FilterBar.module.css'
import viewSwitch from '../../ui/viewSwitch.module.css'

/** How long typing in the title filter waits before the view follows (FR-47: ≤ 150 ms). */
const TEXT_DEBOUNCE_MS = 120

type Option = { value: string; name: string; icon?: ReactNode }

/** The choices of one filter, in the order the project lists them. */
function filterOptions(key: FilterKey, p: ProjectRow): Option[] {
  switch (key) {
    case 'status':
      return orderStatuses(p.statuses ?? []).map((s) => ({ value: s.id, name: s.name, icon: <StatusIcon category={s.category} label={null} /> }))
    case 'type':
      return orderTypes(p.types ?? []).map((t) => ({ value: t.id, name: t.name }))
    case 'assignee':
      return [
        { value: NONE, name: 'Unassigned', icon: <Avatar name="" userId="" /> },
        ...(p.members ?? []).map((m) => ({ value: m.userId, name: m.username, icon: <Avatar name={m.username} userId={m.userId} /> })),
      ]
    case 'priority':
      return PRIORITY_GROUPS.map((v) => ({ value: v, name: PRIORITY_NAME[v], icon: <PriorityIcon priority={v} label={null} /> }))
    case 'label':
      return [...(p.labels ?? []).map((l) => ({ value: l.id, name: l.name, icon: <LabelDot color={l.color} /> })), { value: NONE, name: 'No label' }]
    case 'due':
      return DUE_FILTERS.map((d) => ({ value: d, name: DUE_NAME[d] }))
  }
}

/**
 * The list and board's view controls (DESIGN Board & list → Filter / sort /
 * group; EXPERIENCE Filter / sort / group): the Board/List segment, a ghost
 * Filter button opening a menu of checkable rows per attribute (a count pill
 * and Clear while any is on), Sort and Group menus, and the title filter,
 * which follows typing.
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
  const count = filterCount(view)
  const phone = useIsPhone()
  const manual = view.sort === 'manual'
  const toggle = (key: FilterKey, value: string) => {
    const on = view[key].includes(value)
    onView({ ...view, [key]: on ? view[key].filter((x) => x !== value) : [...view[key], value] })
  }
  return (
    <div className={styles.filterBar} role="group" aria-label="View">
      <ModeSwitch mode={mode} onMode={onMode} />
      <DropdownMenu.Root>
        <DropdownMenu.Trigger className={button.ghostButton} data-testid="filter-button" data-on={count ? '' : undefined} aria-label={count ? `Filter, ${count} on` : 'Filter'}>
          <FilterIcon size={14} />
          Filter
          {count > 0 && <span className={styles.activeCount} aria-hidden="true">{count}</span>}
        </DropdownMenu.Trigger>
        <DropdownMenu.Portal>
          <DropdownMenu.Content className={`${menu.popup} ${styles.filterMenu}`} align="start" sideOffset={4} data-testid="filter-menu" onCloseAutoFocus={keepMovedFocus}>
            {FILTER_KEYS.map((key) => {
              const options = filterOptions(key, project)
              const on = view[key].length
              const items = options.map((o) => (
                <DropdownMenu.CheckboxItem
                  key={o.value}
                  className={`${menu.menuItem} ${menu.choiceItem}`}
                  checked={view[key].includes(o.value)}
                  onSelect={(e) => e.preventDefault()}
                  onCheckedChange={() => toggle(key, o.value)}
                >
                  {o.icon}
                  <span>{o.name}</span>
                  <DropdownMenu.ItemIndicator className={menu.choiceCheck}>
                    <CheckIcon size={14} />
                  </DropdownMenu.ItemIndicator>
                </DropdownMenu.CheckboxItem>
              ))
              // Phone: submenus don't suit touch, so one list with a heading per filter.
              if (phone) {
                return (
                  <DropdownMenu.Group key={key} data-testid={`filter-${key}-menu`}>
                    <DropdownMenu.Label className={menu.menuLabel} data-testid={`filter-${key}`}>{FILTER_NAME[key]}</DropdownMenu.Label>
                    {items}
                  </DropdownMenu.Group>
                )
              }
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
                      {items}
                    </DropdownMenu.SubContent>
                  </DropdownMenu.Portal>
                </DropdownMenu.Sub>
              )
            })}
          </DropdownMenu.Content>
        </DropdownMenu.Portal>
      </DropdownMenu.Root>
      {count > 0 && (
        <button type="button" className={button.textButton} data-testid="filter-clear" onClick={() => onView(clearFilters(view))}>
          Clear
        </button>
      )}
      <ChoiceMenu
        label="Sort"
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
      <ChoiceMenu
        label="Group"
        testId="group"
        value={view.group}
        options={GROUP_FIELDS.map((g) => ({ value: g, name: GROUP_NAME[g] }))}
        onChoose={(g) => onView({ ...view, group: g as GroupField })}
        shown={GROUP_NAME[view.group]}
        spoken={`Group: ${GROUP_NAME[view.group]}`}
      />
      <TitleFilter value={view.q} onChange={(q) => onView({ ...view, q })} />
      {view.group !== 'none' && (
        <button type="button" className={`${button.ghostButton} ${styles.toggleAll}`} disabled={!onToggleAll} onClick={onToggleAll}>
          {allFolded ? <ExpandAllIcon size={14} /> : <CollapseAllIcon size={14} />}
          {allFolded ? 'Expand all' : 'Collapse all'}
        </button>
      )}
    </div>
  )
}

/** A ghost button opening a radio menu (sort, group). */
function ChoiceMenu({ label, testId, value, options, onChoose, shown, spoken, extra }: {
  label: string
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
      <DropdownMenu.Trigger className={button.ghostButton} data-testid={`${testId}-button`} aria-label={spoken}>
        <span className={styles.choiceLabel}>{label}</span> <b className={styles.shownChoice}>{shown}</b>
        <ChevronDownIcon size={12} />
      </DropdownMenu.Trigger>
      <DropdownMenu.Portal>
        <DropdownMenu.Content className={`${menu.popup} ${styles.filterMenu}`} align="start" sideOffset={4} data-testid={`${testId}-menu`} onCloseAutoFocus={keepMovedFocus}>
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

/** The title filter: the view follows typing after a short pause; the view's own changes (Clear) come back into the field. */
function TitleFilter({ value, onChange }: { value: string; onChange: (q: string) => void }) {
  const [text, setText] = useState(value)
  const sent = useRef(value)
  const change = useRef(onChange)
  useEffect(() => {
    change.current = onChange
  })
  useEffect(() => {
    if (value !== sent.current) {
      sent.current = value
      setText(value)
    }
  }, [value])
  useEffect(() => {
    if (text === sent.current) return
    const t = setTimeout(() => {
      sent.current = text
      change.current(text)
    }, TEXT_DEBOUNCE_MS)
    return () => clearTimeout(t)
  }, [text])
  return (
    <input
      type="search"
      className={`${field.fieldInput} ${styles.titleFilter}`}
      placeholder="Filter by title"
      aria-label="Filter issues by title"
      value={text}
      maxLength={200}
      onChange={(e) => setText(e.target.value)}
      onKeyDown={(e) => {
        if (e.key === 'Escape' && text) {
          e.preventDefault()
          e.stopPropagation()
          setText('')
        }
      }}
      autoComplete="off"
      spellCheck={false}
      data-testid="filter-text"
    />
  )
}
