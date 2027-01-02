import { Popover } from 'radix-ui'
import { useEffect, useId, useRef, useState, type KeyboardEvent, type RefObject } from 'react'
import type { Workspace } from '../../data/client'
import type { ProjectRow } from '../../data/issues'
import { BottomSheet } from '../../ui/BottomSheet'
import { Button } from '../../ui/Button'
import { focusMovedOn } from '../../ui/focus'
import { CheckIcon, ChevronDownIcon } from '../../ui/icons'
import { useIsPhone } from '../../ui/useIsPhone'
import { ProjectTile } from '../../ui/ProjectTile'
import { lastProject } from './route'
import picker from '../../ui/FilterPicker.module.css'
import styles from './ProjectPicker.module.css'
import menu from '../../ui/menu.module.css'

/** The project a new issue goes in, as a chip that opens the choice: on Today in the field, on the phone in the new-issue sheet. */
export function ProjectPicker({ orgId, projects, workspaces, selected, open, onOpenChange, onChoose, onLeave, titleRef }: {
  orgId: string
  projects: ProjectRow[]
  workspaces: Workspace[]
  selected: ProjectRow
  open: boolean
  onOpenChange: (open: boolean) => void
  onChoose: (id: string) => void
  /** A press outside the picker and the form around it. */
  onLeave?: () => void
  titleRef: RefObject<HTMLInputElement | null>
}) {
  const phone = useIsPhone()
  const chip = useRef<HTMLButtonElement>(null)
  const picked = useRef(false)
  const outside = useRef(false)
  const trigger = <Button ref={chip} size="small" className={styles.chip} onClick={phone ? () => onOpenChange(true) : undefined} aria-haspopup="listbox" aria-expanded={open}
    aria-label={`Project: ${selected.name} (${selected.keyPrefix}), change project`}
    onKeyDown={(e) => { if (e.key === 'ArrowDown') { e.preventDefault(); onOpenChange(true) } }}>
    <ProjectTile projectId={selected.id} size={14} /><span className={styles.chipName}>{selected.name}</span><code>{selected.keyPrefix}</code><ChevronDownIcon size={12} />
  </Button>
  const choose = (id: string) => { picked.current = true; onChoose(id); onOpenChange(false) }
  /** After a choice, continue typing the issue title. Escape returns to the chip. */
  const focusBack = (moved = false) => {
    const target = picked.current ? titleRef : chip
    picked.current = false
    if (!moved) target.current?.focus()
  }
  const closeFocus = (e: Event) => {
    if (outside.current) { outside.current = false; picked.current = false; return }
    e.preventDefault()
    focusBack(focusMovedOn(e, chip.current))
  }
  const list = <ProjectOptions orgId={orgId} projects={projects} workspaces={workspaces} selected={selected.id} onChoose={choose} focusFilter={!phone} />
  if (phone) return <>
    {trigger}
    {open && <BottomSheet title="Choose project" titled onClose={() => onOpenChange(false)} returnFocus={focusBack}><div className={styles.inSheet}>{list}</div></BottomSheet>}
  </>
  return <Popover.Root open={open} onOpenChange={onOpenChange}>
    <Popover.Trigger asChild>{trigger}</Popover.Trigger>
    <Popover.Portal><Popover.Content className={`${menu.popup} ${styles.popover}`} align="end" sideOffset={8} collisionPadding={8} onOpenAutoFocus={(e) => e.preventDefault()} onCloseAutoFocus={closeFocus} onInteractOutside={(e) => {
      if (!titleRef.current?.closest('form')?.contains(e.target as Node)) { outside.current = true; onLeave?.() }
    }}>
      {list}
    </Popover.Content></Popover.Portal>
  </Popover.Root>
}

function ProjectOptions({ orgId, projects, workspaces, selected, onChoose, focusFilter }: {
  orgId: string; projects: ProjectRow[]; workspaces: Workspace[]; selected: string; onChoose: (id: string) => void; /** Opened with a keyboard at hand: starts in the filter field, and says its keys. */ focusFilter: boolean
}) {
  const [query, setQuery] = useState('')
  const [index, setIndex] = useState(() => Math.max(0, projects.findIndex((p) => p.id === selected)))
  const filter = useRef<HTMLInputElement>(null)
  const list = useRef<HTMLDivElement>(null)
  const id = useId()
  const fold = (s: string) => s.normalize('NFKD').replace(/\p{M}/gu, '').toLowerCase()
  const needle = fold(query.trim())
  const rows = projects.filter((p) => !needle || fold(`${p.name} ${p.keyPrefix}`).includes(needle))
  const at = rows.length ? Math.min(index, rows.length - 1) : -1
  const optionId = (p: ProjectRow) => `${id}-${p.id}`
  useEffect(() => { if (focusFilter) filter.current?.focus() }, [focusFilter])
  useEffect(() => { list.current?.querySelector('[data-highlighted]')?.scrollIntoView?.({ block: 'nearest' }) }, [at, rows.length])
  const onKey = (e: KeyboardEvent<HTMLInputElement>) => {
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault()
      if (rows.length) setIndex(((at < 0 ? 0 : at) + (e.key === 'ArrowDown' ? 1 : -1) + rows.length) % rows.length)
    } else if (e.key === 'Enter' && at >= 0 && !e.nativeEvent.isComposing) {
      e.preventDefault(); onChoose(rows[at].id)
    }
  }
  return <>
    {focusFilter && <label className={menu.menuLabel} htmlFor={`${id}-filter`}>Project</label>}
    <input ref={filter} id={`${id}-filter`} className={picker.input} role="combobox" aria-label="Filter projects" aria-expanded="true" aria-controls={`${id}-list`} aria-autocomplete="list" aria-activedescendant={at >= 0 ? optionId(rows[at]) : undefined} placeholder="Find a project" value={query} onChange={(e) => { setQuery(e.target.value); setIndex(0) }} onKeyDown={onKey} autoComplete="off" />
    <div ref={list} className={picker.list} role="listbox" id={`${id}-list`} aria-label="Project">
      {workspaces.map((workspace) => {
        const matches = rows.filter((p) => p.workspaceId === workspace.id)
        if (!matches.length) return null
        return <div key={workspace.id} role="group" aria-label={workspace.name}><p className={menu.menuLabel}>{workspace.name}</p>
          {matches.map((p) => {
            const i = rows.indexOf(p)
            return <div key={p.id} id={optionId(p)} role="option" aria-selected={p.id === selected} className={`${menu.menuItem} ${menu.choiceItem} ${styles.projectOption}`} data-highlighted={i === at ? '' : undefined} onMouseDown={(e) => e.preventDefault()} onMouseMove={() => setIndex(i)} onClick={() => onChoose(p.id)}>
              <ProjectTile projectId={p.id} size={18} /><span className={`${picker.name} ${styles.optionName}`}>{p.name}</span><code>{p.keyPrefix}</code>{lastProject(orgId, workspace.id) === p.id && <small>Last opened</small>}{p.id === selected && <CheckIcon size={14} />}
            </div>
          })}
        </div>
      })}
      {!rows.length && <p className={picker.empty}>No projects found.</p>}
    </div>
    {focusFilter && <p className={styles.keysHint}>↑ ↓ to navigate · Enter to choose · Esc to close</p>}
  </>
}
