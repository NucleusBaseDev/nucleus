import { Link, useNavigate } from '@tanstack/react-router'
import { useEffect, useId, useMemo, useRef, useState, type KeyboardEvent } from 'react'
import { useOrgProjects } from '../../data/issuesHooks'
import { useSearch, type SearchFilters, type SearchResult } from '../../data/search'
import { announce } from '../../ui/announce'
import { IssueIcon, PageIcon, SearchIcon } from '../../ui/icons'
import { FilterPicker } from '../../ui/FilterPicker'
import { PickerMenu } from '../../ui/PickerMenu'
import { useKbContext } from '../../data/kbContext'
import { validateSearchParams, type SearchParams } from './searchParams'
import './search.css'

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

  const rows = () => [...(list.current?.querySelectorAll<HTMLElement>('.search-result') ?? [])]
  const onFieldKey = (e: KeyboardEvent<HTMLInputElement>) => {
    const first = e.key === 'ArrowDown' ? rows()[0] : undefined
    if (first) {
      e.preventDefault()
      first.focus()
    }
  }
  const onListKey = (e: KeyboardEvent<HTMLUListElement>) => {
    if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return
    const all = rows()
    const i = all.indexOf(document.activeElement as HTMLElement)
    if (i < 0) return
    e.preventDefault()
    if (e.key === 'ArrowUp' && i === 0) input.current?.focus()
    else all[Math.max(0, Math.min(all.length - 1, i + (e.key === 'ArrowDown' ? 1 : -1)))].focus()
  }

  return (
    <section className="search-screen" aria-labelledby="search-title" data-testid="search-screen">
      <header className="search-head">
        <h1 className="search-title" id="search-title">
          Search
        </h1>
        <p className="search-sub">Pages and issues in {org.name} that you can open. An issue key finds its issue.</p>
      </header>
      <div className="search-field">
        <SearchIcon size={16} />
        <input
          ref={input}
          type="search"
          className="field-input search-input"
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
      <p className="sr-only" id={hintId}>
        Results appear as you type. Press Down to move into them.
      </p>
      <div className="search-filters" role="group" aria-label="Filters">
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
          <button type="button" className={`btn-ghost search-filter${params.ws?.length ? ' search-filter-on' : ''}`} aria-label={`Workspace: ${wsName}`} data-testid="search-filter-ws">
            {wsName}
          </button>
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
          <button
            type="button"
            className={`btn-ghost search-filter${params.project?.length ? ' search-filter-on' : ''}`}
            aria-label={`Project: ${projectName}`}
            data-testid="search-filter-project"
          >
            {projectName}
          </button>
        </FilterPicker>
        <PickerMenu
          label="Type"
          testId="search-filter-kind-menu"
          options={KINDS}
          current={params.kind ?? ''}
          onChoose={(v) => setFilters({ kind: (v || undefined) as SearchParams['kind'] })}
          triggerProps={{
            className: `btn-ghost search-filter${params.kind ? ' search-filter-on' : ''}`,
            'aria-label': `Type: ${kindName}`,
            'data-testid': 'search-filter-kind',
          }}
        >
          <span>{kindName}</span>
        </PickerMenu>
        {active > 0 && (
          <button type="button" className="tree-note-btn" onClick={() => setFilters({ ws: [], project: [], kind: undefined })} data-testid="search-clear">
            Clear filters
          </button>
        )}
      </div>

      {!q.trim() ? (
        <p className="search-note" data-testid="search-empty">
          Type to search titles and text.
        </p>
      ) : search.isError ? (
        <p className="search-note" role="alert" data-testid="search-error">
          Search failed.{' '}
          <button type="button" className="tree-note-btn" onClick={() => void search.refetch()}>
            Retry
          </button>
        </p>
      ) : !results ? (
        <p className="search-note">Searching…</p>
      ) : results.length === 0 ? (
        <p className="search-note" data-testid="search-none">
          No matches.
        </p>
      ) : (
        <ul className="search-results" ref={list} onKeyDown={onListKey} aria-label="Results" aria-busy={!settled} data-testid="search-results">
          {results.map((r) => (
            <li key={`${r.kind}:${r.id}`}>
              <ResultLink orgId={orgId} r={r} />
            </li>
          ))}
        </ul>
      )}
    </section>
  )
}

function ResultLink({ orgId, r }: { orgId: string; r: SearchResult }) {
  const where = [r.workspaceName, r.kind === 'issue' ? r.projectName : r.folderName].filter(Boolean).join(' · ')
  const body = (
    <>
      <span className="search-result-icon">{r.kind === 'issue' ? <IssueIcon size={15} /> : <PageIcon size={15} />}</span>
      <span className="search-result-main">
        <span className="search-result-top">
          {r.key && <span className="issue-key">{r.key}</span>}
          <span className="search-result-title">{r.title}</span>
        </span>
        <span className="search-result-where">
          {r.kind === 'issue' ? 'Issue' : 'Page'} · {where}
        </span>
        {r.snippet.length > 0 && (
          <span className="search-result-snippet">
            {r.snippet.map((s, i) => (s.match ? <mark key={i}>{s.text}</mark> : <span key={i}>{s.text}</span>))}
          </span>
        )}
      </span>
    </>
  )
  return r.kind === 'issue' ? (
    <Link className="search-result" to="/o/$orgId/issue/$issueKey" params={{ orgId, issueKey: r.key! }} data-testid="search-result">
      {body}
    </Link>
  ) : (
    <Link className="search-result" to="/o/$orgId/page/$pageId" params={{ orgId, pageId: r.id }} data-testid="search-result">
      {body}
    </Link>
  )
}
