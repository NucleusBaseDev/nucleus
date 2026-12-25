import { useEffect, useId, useRef, useState, type CSSProperties, type KeyboardEvent, type Ref } from 'react'
import { classes } from '../ui/classes'
import { StatusIcon } from '../ui/StatusIcon'
import { IssueIcon, PageIcon } from './icons'
import type { EditorLinks, LinkHeading, LinkIssue, LinkPage } from './links'
import styles from './LinkPicker.module.css'
import spoken from './spokenText.module.css'

/** Text compared ignoring case and accents, like the page and issue filters. */
const fold = (s: string) => s.normalize('NFKD').replace(/\p{M}/gu, '').toLowerCase()

export type LinkPick =
  | { kind: 'page'; page: LinkPage }
  | { kind: 'section'; page: LinkPage; heading: LinkHeading }
  | { kind: 'issue'; issue: LinkIssue }

type Row =
  | { kind: 'page'; key: string; page: LinkPage }
  | { kind: 'issue'; key: string; issue: LinkIssue }
  | { kind: 'heading'; key: string; page: LinkPage; heading: LinkHeading }

export interface LinkPickerProps {
  mode: 'page' | 'issue'
  links: EditorLinks
  initialQuery?: string
  /** Page mode: → on a page lists its headings and picks a section link. */
  sections?: boolean
  /** Pages or issues not to offer (already linked, or the issue itself). */
  exclude?: Set<string>
  /** Page mode: only pages this accepts are offered (for example, pages the user may edit). */
  allow?: (pageId: string) => boolean
  onPick: (pick: LinkPick) => void
  /** The picker's title, instead of "Link to issue" or "Link to page". */
  heading?: string
  /** Esc closes with 'cancel' (focus goes back to the invoker); Tab or a click elsewhere with 'leave'. */
  onClose: (how: 'cancel' | 'leave') => void
  style?: CSSProperties
  className?: string
  pickerRef?: Ref<HTMLDivElement>
  'data-above'?: boolean
}

/**
 * The page and issue pickers (DESIGN Link-to-issue picker; EXPERIENCE Slash
 * menu, Link-to-issue picker): a menu-surface listbox with a filter field
 * that keeps focus. Typing filters; ↑/↓ choose; Enter picks; Esc closes;
 * Tab leaves and closes (non-modal). The issue picker covers the whole
 * organization, open issues first and done issues last with their titles
 * struck. In the page picker, → on a page lists its headings (← back) and
 * Enter there picks a section link.
 */
export function LinkPicker({ mode, links, initialQuery = '', sections = false, exclude, allow, onPick, heading, onClose, style, className, pickerRef, ...rest }: LinkPickerProps) {
  const [query, setQuery] = useState(initialQuery)
  const [index, setIndex] = useState(0)
  const [headingsOf, setHeadingsOf] = useState<{ page: LinkPage; headings: LinkHeading[] | null; failed?: boolean } | null>(null)
  const input = useRef<HTMLInputElement>(null)
  const list = useRef<HTMLDivElement>(null)
  const listId = useId()
  const pages = links.usePages(mode === 'page' && !headingsOf ? query : '')
  const issues = links.useIssues(mode === 'issue' ? query : '')

  // Focus moves into the filter field once the picker is placed (a frame later).
  useEffect(() => {
    input.current?.focus()
    const f = requestAnimationFrame(() => input.current?.focus())
    return () => cancelAnimationFrame(f)
  }, [])

  let rows: Row[] = []
  let loading = false
  if (headingsOf) {
    loading = headingsOf.headings === null
    const q = fold(query.trim())
    rows = (headingsOf.headings ?? [])
      .filter((h) => !q || fold(h.text).includes(q))
      .map((h) => ({ kind: 'heading', key: h.id, page: headingsOf.page, heading: h }))
  } else if (mode === 'page') {
    loading = !pages
    rows = (pages ?? []).filter((p) => !exclude?.has(p.id) && (!allow || allow(p.id))).map((p) => ({ kind: 'page', key: p.id, page: p }))
  } else {
    loading = !issues
    rows = (issues ?? []).filter((i) => !exclude?.has(i.id)).map((i) => ({ kind: 'issue', key: i.id, issue: i }))
  }
  const at = rows.length ? Math.min(index, rows.length - 1) : -1
  const current = at >= 0 ? rows[at] : undefined
  const optionId = (i: number) => `${listId}-opt-${i}`

  useEffect(() => {
    list.current?.querySelector('[aria-selected="true"]')?.scrollIntoView({ block: 'nearest' })
  }, [at, rows.length])

  const pick = (r: Row) => {
    if (r.kind === 'page') onPick({ kind: 'page', page: r.page })
    else if (r.kind === 'heading') onPick({ kind: 'section', page: r.page, heading: r.heading })
    else onPick({ kind: 'issue', issue: r.issue })
  }

  const openHeadings = (page: LinkPage) => {
    setHeadingsOf({ page, headings: null })
    setQuery('')
    setIndex(0)
    links.headings(page.id).then(
      (headings) => setHeadingsOf((h) => (h?.page.id === page.id ? { page, headings } : h)),
      () => setHeadingsOf((h) => (h?.page.id === page.id ? { page, headings: [], failed: true } : h)),
    )
  }

  const onKey = (e: KeyboardEvent<HTMLInputElement>) => {
    const n = rows.length
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault()
      if (n) setIndex(((at < 0 ? 0 : at) + (e.key === 'ArrowDown' ? 1 : -1) + n) % n)
    } else if (e.key === 'Enter') {
      e.preventDefault()
      if (current) pick(current)
    } else if (e.key === 'Escape') {
      e.preventDefault()
      e.stopPropagation()
      if (headingsOf) {
        setHeadingsOf(null)
        setQuery('')
      } else onClose('cancel')
    } else if (e.key === 'ArrowRight' && sections && current?.kind === 'page' && e.currentTarget.selectionStart === e.currentTarget.value.length) {
      e.preventDefault()
      openHeadings(current.page)
    } else if (e.key === 'ArrowLeft' && headingsOf && e.currentTarget.selectionStart === 0) {
      e.preventDefault()
      setHeadingsOf(null)
      setQuery('')
      setIndex(0)
    } else if (e.key === 'Tab') {
      onClose('leave')
    }
  }

  const title = headingsOf ? `Sections of ${headingsOf.page.name}` : heading ?? (mode === 'issue' ? 'Link to issue' : 'Link to page')
  const group = headingsOf ? 'Headings' : mode === 'issue' ? 'Issues' : 'Pages'
  const empty = loading
    ? 'Loading…'
    : headingsOf?.failed
      ? 'Couldn’t load headings.'
      : headingsOf
        ? 'No headings on this page.'
        : mode === 'issue' ? 'No issues match.' : 'No pages match.'

  return (
    <div
      ref={pickerRef}
      className={classes(styles.linkPicker, className)}
      data-link-picker=""
      data-testid={`${mode}-picker`}
      style={style}
      data-above={rest['data-above'] || undefined}
      onMouseDown={(e) => {
        // Keep focus in the filter field while pointing at the list.
        if (e.target !== input.current) e.preventDefault()
      }}
    >
      <div className={styles.pickerHead}>
        <span className={styles.pickerTile} aria-hidden="true">
          {mode === 'issue' ? <IssueIcon /> : <PageIcon />}
        </span>
        <span className={styles.pickerTitle}>{title}</span>
        <code className={styles.pickerScope}>{mode === 'issue' ? 'All projects' : 'This organization'}</code>
      </div>
      {/* A form, so a soft keyboard's Enter (Go) also picks: it submits even when no key event says Enter. */}
      <form
        noValidate
        className={styles.pickerForm}
        onSubmit={(e) => {
          e.preventDefault()
          if (current) pick(current)
        }}
      >
      <input
        ref={input}
        className={styles.pickerInput}
        type="text"
        role="combobox"
        aria-label={headingsOf ? `Filter headings of ${headingsOf.page.name}` : mode === 'issue' ? 'Find an issue' : 'Find a page'}
        aria-expanded="true"
        aria-controls={listId}
        aria-activedescendant={current ? optionId(at) : undefined}
        aria-autocomplete="list"
        placeholder={headingsOf ? 'Filter headings' : mode === 'issue' ? 'Key or title' : 'Page name'}
        value={query}
        onChange={(e) => {
          setQuery(e.target.value)
          setIndex(0)
        }}
        onKeyDown={onKey}
        onBlur={(e) => {
          const next = e.relatedTarget as Node | null
          if (!next || !e.currentTarget.closest('[data-link-picker]')?.contains(next)) onClose('leave')
        }}
      />
      </form>
      <div className={styles.pickerGroup} aria-hidden="true">
        {group}
      </div>
      <div id={listId} ref={list} role="listbox" aria-label={group} className={styles.pickerList}>
        {rows.length === 0 && <div className={styles.pickerEmpty}>{empty}</div>}
        {rows.map((r, i) => (
          <div
            key={r.key}
            id={optionId(i)}
            role="option"
            aria-selected={i === at}
            className={styles.pickerItem}
            data-done={(r.kind === 'issue' && r.issue.category === 'done') || undefined}
            onPointerEnter={(e) => e.pointerType === 'mouse' && setIndex(i)}
            onClick={() => pick(r)}
          >
            {r.kind === 'issue' ? (
              <>
                <StatusIcon category={r.issue.category} label={null} size={14} />
                <code className={styles.pickerKey}>{r.issue.key}</code>
                <span className={styles.pickerLabel}>{r.issue.title}</span>
                <span className={styles.pickerNote}>{r.issue.projectName}</span>
                <span className={spoken.spoken}>, {r.issue.statusName}</span>
              </>
            ) : r.kind === 'page' ? (
              <>
                <PageIcon />
                <span className={styles.pickerLabel}>{r.page.name}</span>
                <span className={styles.pickerNote}>{r.page.path}</span>
                {sections && (
                  <button
                    type="button"
                    className={styles.pickerMore}
                    tabIndex={-1}
                    aria-label={`Sections of ${r.page.name}`}
                    onClick={(e) => {
                      e.stopPropagation()
                      openHeadings(r.page)
                      input.current?.focus()
                    }}
                  >
                    →
                  </button>
                )}
              </>
            ) : (
              <>
                <span className={styles.pickerLevel} aria-hidden="true">
                  H{r.heading.level}
                </span>
                <span className={styles.pickerLabel}>{r.heading.text}</span>
              </>
            )}
          </div>
        ))}
      </div>
      <div className={styles.pickerFoot} aria-hidden="true">
        ↑↓ choose · ↵ insert{sections && !headingsOf ? ' · → sections' : ''}
        {headingsOf ? ' · ← pages' : ''} · esc close
      </div>
    </div>
  )
}
