import { Dialog, Popover } from 'radix-ui'
import { useEffect, useId, useRef, useState, type KeyboardEvent, type RefObject } from 'react'
import type { Workspace } from '../../data/client'
import type { ProjectRow } from '../../data/issues'
import { Button, IconButton } from '../../ui/Button'
import { focusMovedOn } from '../../ui/focus'
import { CheckIcon, ChevronDownIcon, CloseIcon } from '../../ui/icons'
import { useIsPhone } from '../../ui/useIsPhone'
import { ProjectTile } from '../../ui/ProjectTile'
import { lastProject } from '../issues'
import picker from '../../ui/FilterPicker.module.css'
import dialog from '../../ui/dialog.module.css'
import styles from './ProjectPicker.module.css'
import menu from '../../ui/menu.module.css'

/** The quick-add project picker: the selection lasts until the composer loses focus. */
export function ProjectPicker({ orgId, projects, workspaces, selected, open, onOpenChange, onChoose, onLeave, titleRef }: {
  orgId: string
  projects: ProjectRow[]
  workspaces: Workspace[]
  selected: ProjectRow
  open: boolean
  onOpenChange: (open: boolean) => void
  onChoose: (id: string) => void
  onLeave: () => void
  titleRef: RefObject<HTMLInputElement | null>
}) {
  const phone = useIsPhone()
  const chip = useRef<HTMLButtonElement>(null)
  const picked = useRef(false)
  const outside = useRef(false)
  const trigger = <Button ref={chip} size="small" className={styles.chip} aria-haspopup="listbox" aria-expanded={open}
    aria-label={`Project: ${selected.name} (${selected.keyPrefix}), change project`}
    onKeyDown={(e) => { if (e.key === 'ArrowDown') { e.preventDefault(); onOpenChange(true) } }}>
    <ProjectTile projectId={selected.id} size={14} /><span className={styles.chipName}>{selected.name}</span><code>{selected.keyPrefix}</code><ChevronDownIcon size={12} />
  </Button>
  const choose = (id: string) => { picked.current = true; onChoose(id); onOpenChange(false) }
  const closeFocus = (e: Event) => {
    if (outside.current) { outside.current = false; picked.current = false; return }
    e.preventDefault()
    // After a choice, continue typing the issue title. Escape returns to the chip.
    const target = picked.current ? titleRef : chip
    picked.current = false
    if (!focusMovedOn(e, chip.current)) target.current?.focus()
  }
  const list = <ProjectOptions orgId={orgId} projects={projects} workspaces={workspaces} selected={selected.id} onChoose={choose} focusFilter />
  if (phone) return <Dialog.Root open={open} onOpenChange={onOpenChange}>
    <Dialog.Trigger asChild>{trigger}</Dialog.Trigger>
    <Dialog.Portal><Dialog.Overlay className={dialog.scrim} /><Dialog.Content className={styles.bottomSheet} aria-describedby={undefined} onCloseAutoFocus={closeFocus} onOpenAutoFocus={(e) => e.preventDefault()}>
      <div className={`${dialog.sheetHead} ${styles.sheetHead}`}><Dialog.Title>Choose project</Dialog.Title><Dialog.Close asChild><IconButton aria-label="Close"><CloseIcon size={16} /></IconButton></Dialog.Close></div>
      {list}
    </Dialog.Content></Dialog.Portal>
  </Dialog.Root>
  return <Popover.Root open={open} onOpenChange={onOpenChange}>
    <Popover.Trigger asChild>{trigger}</Popover.Trigger>
    <Popover.Portal><Popover.Content className={`${menu.popup} ${styles.popover}`} align="end" sideOffset={8} collisionPadding={8} onOpenAutoFocus={(e) => e.preventDefault()} onCloseAutoFocus={closeFocus} onInteractOutside={(e) => {
      if (!titleRef.current?.closest('form')?.contains(e.target as Node)) { outside.current = true; onLeave() }
    }}>
      {list}
    </Popover.Content></Popover.Portal>
  </Popover.Root>
}

function ProjectOptions({ orgId, projects, workspaces, selected, onChoose, focusFilter }: {
  orgId: string; projects: ProjectRow[]; workspaces: Workspace[]; selected: string; onChoose: (id: string) => void; focusFilter: boolean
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
    <label className={menu.menuLabel} htmlFor={`${id}-filter`}>Project</label>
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
    <p className={styles.keysHint}>↑ ↓ to navigate · Enter to choose · Esc to close</p>
  </>
}
