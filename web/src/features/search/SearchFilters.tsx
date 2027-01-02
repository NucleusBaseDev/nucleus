import { useRef, useState } from 'react'
import type { Workspace } from '../../data/client'
import type { ProjectRow } from '../../data/issues'
import { BottomSheet } from '../../ui/BottomSheet'
import { Button, IconButton } from '../../ui/Button'
import { buttonLook } from '../../ui/buttonLook'
import { filterName } from '../../ui/filterName'
import { FilterPicker } from '../../ui/FilterPicker'
import { FilterIcon } from '../../ui/icons'
import { PickerMenu } from '../../ui/PickerMenu'
import type { SearchParams } from './searchParams'
import styles from './SearchScreen.module.css'

const KINDS = [
  { value: '', name: 'Pages and issues' },
  { value: 'page', name: 'Pages' },
  { value: 'issue', name: 'Issues' },
]

type Props = { params: SearchParams; workspaces: Workspace[]; projects: ProjectRow[]; onFilters: (patch: SearchParams) => void }

const countOf = (params: SearchParams) => (params.ws?.length ?? 0) + (params.project?.length ?? 0) + (params.kind ? 1 : 0)

const named = (ids: string[] | undefined, options: { value: string; name: string }[], any: string, many: string) =>
  !ids?.length ? any : ids.length === 1 ? (options.find((o) => o.value === ids[0])?.name ?? any) : `${ids.length} ${many}`

/** The filters of Search (FR-53): workspaces, projects, and pages or issues. */
export function SearchFilters({ params, workspaces, projects, onFilters }: Props) {
  const [picker, setPicker] = useState<'' | 'ws' | 'project'>('')
  const toggle = (key: 'ws' | 'project', value: string) => {
    const cur = params[key] ?? []
    onFilters({ [key]: cur.includes(value) ? cur.filter((v) => v !== value) : [...cur, value] })
  }
  const wsOptions = workspaces.map((w) => ({ value: w.id, name: w.name }))
  const projectOptions = projects
    .filter((p) => !params.ws?.length || params.ws.includes(p.workspaceId))
    .map((p) => ({ value: p.id, name: p.name }))
  const wsName = named(params.ws, wsOptions, 'Any workspace', 'workspaces')
  const projectName = named(params.project, projectOptions, 'Any project', 'projects')
  const kindName = KINDS.find((k) => k.value === (params.kind ?? ''))!.name
  return (
    <div className={styles.searchFilters} role="group" aria-label="Filters">
      <FilterPicker
        label="Workspaces"
        testId="search-filter-ws-menu"
        placeholder="Filter workspaces"
        options={wsOptions}
        selected={params.ws ?? []}
        multiple
        onChoose={(v) => toggle('ws', v)}
        open={picker === 'ws'}
        onOpenChange={(o) => setPicker(o ? 'ws' : '')}
      >
        <Button aria-label={`Workspace: ${wsName}`} data-testid="search-filter-ws" on={!!params.ws?.length}>
          {wsName}
        </Button>
      </FilterPicker>
      <FilterPicker
        label="Projects"
        testId="search-filter-project-menu"
        placeholder="Filter projects"
        options={projectOptions}
        selected={params.project ?? []}
        multiple
        empty="No projects."
        onChoose={(v) => toggle('project', v)}
        open={picker === 'project'}
        onOpenChange={(o) => setPicker(o ? 'project' : '')}
      >
        <Button aria-label={`Project: ${projectName}`} data-testid="search-filter-project" on={!!params.project?.length}>
          {projectName}
        </Button>
      </FilterPicker>
      <PickerMenu
        label="Type"
        testId="search-filter-kind-menu"
        options={KINDS}
        current={params.kind ?? ''}
        onChoose={(v) => onFilters({ kind: (v || undefined) as SearchParams['kind'] })}
        triggerProps={{
          className: buttonLook(),
          'aria-label': `Type: ${kindName}`,
          'data-testid': 'search-filter-kind',
          'data-on': params.kind ? '' : undefined,
        }}
      >
        <span>{kindName}</span>
      </PickerMenu>
      {countOf(params) > 0 && (
        <Button kind="quiet" size="small" onClick={() => onFilters({ ws: [], project: [], kind: undefined })} data-testid="search-clear">
          Clear filters
        </Button>
      )}
    </div>
  )
}

/** The phone's Filter button in the header, whose sheet holds them. */
export function PhoneSearchFilters(props: Props) {
  const count = countOf(props.params)
  const [open, setOpen] = useState(false)
  const button = useRef<HTMLButtonElement>(null)
  return (
    <>
      <IconButton ref={button} aria-label={filterName(count)} aria-haspopup="dialog" on={count > 0} onClick={() => setOpen(true)} data-testid="search-filter-button">
        <FilterIcon size={20} />
      </IconButton>
      {open && (
        <BottomSheet title="Filter" titled testId="search-filter-sheet" onClose={() => setOpen(false)} returnFocus={() => button.current?.focus()}>
          <SearchFilters {...props} />
        </BottomSheet>
      )}
    </>
  )
}
