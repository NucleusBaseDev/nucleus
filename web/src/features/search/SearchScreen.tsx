import { Link, useNavigate } from '@tanstack/react-router'
import { useEffect, useId, useMemo, useRef, useState, type KeyboardEvent } from 'react'
import type { StatusJSON } from '../../data/client'
import { useOrgProjects, useProjectCatalogs } from '../../data/issuesHooks'
import { useSearch, type SearchFilters, type SearchResult } from '../../data/search'
import { Button } from '../../ui/Button'
import { announce } from '../../ui/announce'
import { PageIcon, SearchIcon } from '../../ui/icons'
import { FilterPicker } from '../../ui/FilterPicker'
import { IssueLine } from '../../ui/IssueLine'
import { PickerMenu } from '../../ui/PickerMenu'
import { useKbContext } from '../../data/kbContext'
import { validateSearchParams, type SearchParams } from './searchParams'
import { RowLine } from '../../ui/RowLine'
import { ScreenHeader } from '../../ui/ScreenHeader'
import { useScreenTitle } from '../../ui/screenTitle'
import { buttonLook } from '../../ui/buttonLook'
import field from '../../ui/field.module.css'
import rows from '../../ui/rows.module.css'
import srOnly from '../../ui/srOnly.module.css'
import styles from './SearchScreen.module.css'

/** How long typing must pause before the query is asked (NFR-4: results within 100 ms of it). */
const SETTLE_MS = 120

const KINDS = [
  { value: '', name: 'Pages and issues' },
  { value: 'page', name: 'Pages' },
  { value: 'issue', name: 'Issues' },
]

/**
 * /o/<org>/search: search the organization (FR-52, FR-53; EXPERIENCE
 * Search). Results follow typing; filters narrow to workspaces, projects,
 * and pages or issues. ↓ from the field moves into the results, ↑/↓ move
 * between them, Enter opens one; the count is announced as typing pauses.
 */
export function SearchScreen({ params }: { params: SearchParams }) {
  const { orgId, org } = useKbContext()
  const navigate = useNavigate()
  const [text, setText] = useState(params.q ?? '')
  const [q, setQ] = useState(params.q ?? '')
  const [picker, setPicker] = useState<'' | 'ws' | 'project'>('')
  const input = useRef<HTMLInputElement>(null)
  const list = useRef<HTMLUListElement>(null)
  const hintId = useId()
  const filters: SearchFilters = useMemo(
    () => ({ workspaces: params.ws, projects: params.project, kind: params.kind }),
    [params.ws, params.project, params.kind],
  )
  const search = useSearch(orgId, q, filters)
  const { projects } = useOrgProjects(orgId, org.workspaces)
  useScreenTitle('Search')
  const projectOf = useProjectCatalogs(orgId, (search.data ?? []).flatMap((r) => (r.kind === 'issue' && r.projectId ? [r.projectId] : [])))
  /** Where a result is: its project or folder, after its workspace where there are several. */
  const placeOf = (r: SearchResult, inside: string | undefined) => [(org.workspaces.length > 1 || !inside) && r.workspaceName, inside].filter(Boolean).join(' · ')

  useEffect(() => input.current?.focus(), [])

  // The query settles, then the URL follows it (replacing, so Back leaves the screen).
  useEffect(() => {
    if (text === q) return
    const t = setTimeout(() => {
      setQ(text)
      void navigate({ to: '/o/$orgId/search', params: { orgId }, search: (s: SearchParams) => ({ ...s, q: text || undefined }), state: true, replace: true })
    }, SETTLE_MS)
    return () => clearTimeout(t)
  }, [text, q, orgId, navigate])

  const results = q.trim() && search.data ? search.data : undefined
  const settled = !search.isFetching && !search.isPlaceholderData
  // The count is announced once the results for the settled query arrive.
  useEffect(() => {
    if (!results || !settled) return
    announce(results.length === 0 ? 'No matches.' : results.length === 1 ? '1 result' : `${results.length} results`)
  }, [results, settled])

  const setFilters = (patch: SearchParams) =>
    void navigate({
      to: '/o/$orgId/search',
      params: { orgId },
      search: (s: SearchParams) => validateSearchParams({ ...s, ...patch }),
      state: true,
      replace: true,
    })
  const toggle = (key: 'ws' | 'project', value: string) => {
    const cur = params[key] ?? []
    setFilters({ [key]: cur.includes(value) ? cur.filter((v) => v !== value) : [...cur, value] })
  }

  const wsOptions = org.workspaces.map((w) => ({ value: w.id, name: w.name }))
  const projectOptions = projects
    .filter((p) => !params.ws?.length || params.ws.includes(p.workspaceId))
    .map((p) => ({ value: p.id, name: p.name }))
  const named = (ids: string[] | undefined, opts: { value: string; name: string }[], any: string, many: string) =>
    !ids?.length ? any : ids.length === 1 ? (opts.find((o) => o.value === ids[0])?.name ?? any) : `${ids.length} ${many}`
  const wsName = named(params.ws, wsOptions, 'Any workspace', 'workspaces')
  const projectName = named(params.project, projectOptions, 'Any project', 'projects')
  const kindName = KINDS.find((k) => k.value === (params.kind ?? ''))!.name
  const active = (params.ws?.length ?? 0) + (params.project?.length ?? 0) + (params.kind ? 1 : 0)

  const links = () => [...(list.current?.querySelectorAll<HTMLElement>('[data-testid="search-result"]') ?? [])]
  const onFieldKey = (e: KeyboardEvent<HTMLInputElement>) => {
    const first = e.key === 'ArrowDown' ? links()[0] : undefined
    if (first) {
      e.preventDefault()
      first.focus()
    }
  }
  const onListKey = (e: KeyboardEvent<HTMLUListElement>) => {
    if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return
    const all = links()
    const i = all.indexOf(document.activeElement as HTMLElement)
    if (i < 0) return
    e.preventDefault()
    if (e.key === 'ArrowUp' && i === 0) input.current?.focus()
    else all[Math.max(0, Math.min(all.length - 1, i + (e.key === 'ArrowDown' ? 1 : -1)))].focus()
  }

  return (
    <section className={styles.searchScreen} aria-labelledby="search-title" data-testid="search-screen">
      <ScreenHeader
        id="search-title"
        title="Search"
        summary={results ? `${results.length === 1 ? '1 result' : `${results.length} results`} in ${org.name}` : `Pages and issues in ${org.name} that you can open`}
        tile={false}
        focus="never"
      />
      <div className={styles.searchField}>
        <SearchIcon size={16} />
        <input
          ref={input}
          type="search"
          className={`${field.fieldInput} ${styles.searchInput}`}
          aria-label={`Search ${org.name}`}
          aria-describedby={hintId}
          placeholder="Search pages and issues"
          value={text}
          maxLength={200}
          onChange={(e) => setText(e.target.value)}
          onKeyDown={onFieldKey}
          data-testid="search-input"
        />
      </div>
      <p className={srOnly.srOnly} id={hintId}>
        Results appear as you type. Press Down to move into them.
      </p>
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
          <Button
            aria-label={`Project: ${projectName}`}
            data-testid="search-filter-project"
            on={!!params.project?.length}
          >
            {projectName}
          </Button>
        </FilterPicker>
        <PickerMenu
          label="Type"
          testId="search-filter-kind-menu"
          options={KINDS}
          current={params.kind ?? ''}
          onChoose={(v) => setFilters({ kind: (v || undefined) as SearchParams['kind'] })}
          triggerProps={{
            className: buttonLook(),
            'aria-label': `Type: ${kindName}`,
            'data-testid': 'search-filter-kind',
            'data-on': params.kind ? '' : undefined,
          }}
        >
          <span>{kindName}</span>
        </PickerMenu>
        {active > 0 && (
          <Button kind="quiet" size="small" onClick={() => setFilters({ ws: [], project: [], kind: undefined })} data-testid="search-clear">
            Clear filters
          </Button>
        )}
      </div>

      {!q.trim() ? (
        <p className={styles.searchNote} data-testid="search-empty">
          Type to search titles and text. An issue key finds its issue.
        </p>
      ) : search.isError ? (
        <p className={styles.searchNote} role="alert" data-testid="search-error">
          Search failed.{' '}
          <Button kind="quiet" size="small" onClick={() => void search.refetch()}>
            Retry
          </Button>
        </p>
      ) : !results ? (
        <p className={styles.searchNote}>Searching…</p>
      ) : results.length === 0 ? (
        <p className={styles.searchNote} data-testid="search-none">
          No matches.
        </p>
      ) : (
        <div className={styles.results}>
          <ul className={rows.rows} ref={list} onKeyDown={onListKey} aria-label="Results" aria-busy={!settled} data-testid="search-results">
            {results.map((r) => (
              <li key={`${r.kind}:${r.id}`} className={rows.row}>
                {r.kind === 'issue' ? (
                  <IssueResult orgId={orgId} r={r} statuses={projectOf(r.projectId ?? '')?.statuses} place={placeOf(r, r.projectName)} />
                ) : (
                  <PageResult orgId={orgId} r={r} place={placeOf(r, r.folderName)} />
                )}
              </li>
            ))}
          </ul>
        </div>
      )}
    </section>
  )
}

type ResultProps = { orgId: string; r: SearchResult; place: string }

/** The line that matched, with the words marked; undefined where only the title or the key did. */
function snippetOf(r: SearchResult) {
  return r.snippet.length > 0 ? r.snippet.map((s, i) => (s.match ? <mark key={i}>{s.text}</mark> : <span key={i}>{s.text}</span>)) : undefined
}

/** An issue: the shared row, with its status as the answer has it. */
function IssueResult({ orgId, r, place, statuses }: ResultProps & { statuses: StatusJSON[] | undefined }) {
  // Until the project's statuses are read, the category alone gives the icon.
  const status = statuses?.find((s) => s.id === r.status?.id) ?? r.status
  return (
    <IssueLine
      issueKey={r.key!}
      title={r.title}
      status={status}
      statuses={statuses}
      note={snippetOf(r)}
      ownEnd={<span>{place}</span>}
      phone="wrapped"
      open={(main) => <Link {...main} to="/o/$orgId/issue/$issueKey" params={{ orgId, issueKey: r.key! }} data-testid="search-result" />}
    />
  )
}

function PageResult({ orgId, r, place }: ResultProps) {
  return (
    <RowLine
      icon={<PageIcon size={15} />}
      mark="Page"
      title={r.title}
      note={snippetOf(r)}
      ownEnd={<span>{place}</span>}
      phone="wrapped"
      open={(main) => <Link {...main} to="/o/$orgId/page/$pageId" params={{ orgId, pageId: r.id }} data-testid="search-result" />}
    />
  )
}
