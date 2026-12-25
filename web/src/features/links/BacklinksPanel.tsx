import { Link } from '@tanstack/react-router'
import { useId, useState } from 'react'
import type { IssueSummaryJSON, PageSummaryJSON } from '../../data/client'
import { sortByLinked, type SortOrder } from '../../data/links'
import { useBacklinks } from '../../data/linksHooks'
import { PageIcon } from '../../ui/icons'
import { StatusIcon } from '../../ui/StatusIcon'
import { LinkGlyph } from './LinkGlyph'
import section from '../../ui/itemSection.module.css'
import styles from './BacklinksPanel.module.css'

type Card = { kind: 'issue'; id: string; linkedAt: string; issue: IssueSummaryJSON } | { kind: 'page'; id: string; linkedAt: string; page: PageSummaryJSON }

type Kind = 'all' | Card['kind']

function KindFilter({ label, items, value, onChange }: {
  label: string
  items: { kind: Card['kind'] }[]
  value: Kind
  onChange: (kind: Kind) => void
}) {
  const name = useId()
  const issues = items.filter((item) => item.kind === 'issue').length
  const choices = [
    { kind: 'all', label: 'All', count: items.length },
    { kind: 'issue', label: 'Issues', count: issues },
    { kind: 'page', label: 'Pages', count: items.length - issues },
  ] as const
  return (
    <div className={styles.kindFilter} role="radiogroup" aria-label={label}>
      {choices.map((choice) => (
        <label key={choice.kind}>
          <input type="radio" name={name} value={choice.kind} checked={value === choice.kind} onChange={() => onChange(choice.kind)} />
          <span>{choice.label} {choice.count}</span>
        </label>
      ))}
    </div>
  )
}

/**
 * The page's Backlinks panel (DESIGN Backlinks panel; EXPERIENCE Backlinks
 * panel): "Backlinks N" with issue cards (status icon, mono key, title,
 * status pill) and page cards, sortable by link date, then "Links out".
 * Done issues keep their place, struck and muted with the Done pill. Beside
 * the editor on wide screens; below the page content when narrower.
 */
export function BacklinksPanel({ orgId, pageId, enabled = true }: { orgId: string; pageId: string; enabled?: boolean }) {
  const q = useBacklinks(orgId, pageId, enabled)
  const [order, setOrder] = useState<SortOrder>('newest')
  return <LinkLists key={pageId} orgId={orgId} q={q} order={order} setOrder={setOrder} />
}

function LinkLists({ orgId, q, order, setOrder }: {
  orgId: string
  q: ReturnType<typeof useBacklinks>
  order: SortOrder
  setOrder: (order: SortOrder) => void
}) {
  const [incoming, setIncoming] = useState<Kind>('all')
  const [outgoing, setOutgoing] = useState<Kind>('all')
  const data = q.data
  const cards: Card[] = data
    ? sortByLinked<Card>(
        [
          ...data.issues.map((i): Card => ({ kind: 'issue', id: i.id, linkedAt: i.linkedAt, issue: i })),
          ...data.pages.map((p): Card => ({ kind: 'page', id: p.id, linkedAt: p.linkedAt, page: p })),
        ],
        order,
      )
    : []
  const out = data?.linksOut ?? []
  const visibleCards = cards.filter((card) => incoming === 'all' || card.kind === incoming)
  const visibleOut = out.filter((link) => outgoing === 'all' || link.kind === outgoing)

  return (
    <aside className={styles.backlinksPanel} aria-labelledby="backlinks-label" data-testid="backlinks">
      <div className={styles.panelHead}>
        <h2 className={styles.panelLabel} id="backlinks-label">
          <LinkGlyph />
          Backlinks <b data-testid="backlinks-count">{data ? visibleCards.length : ''}</b>
        </h2>
        {cards.length > 1 && (
          <div className={styles.sort} role="group" aria-label="Sort backlinks by link date">
            {(['newest', 'oldest'] as const).map((o) => (
              <button key={o} type="button" aria-pressed={order === o} onClick={() => setOrder(o)}>
                {o === 'newest' ? 'Newest' : 'Oldest'}
              </button>
            ))}
          </div>
        )}
      </div>
      {q.isPending && <p className={section.sectionNote}>Loading…</p>}
      {q.isError && <p className={section.sectionNote}>Backlinks could not be loaded.</p>}
      {data?.truncated && (
        <p className={section.sectionNote} data-testid="backlinks-truncated">
          Showing first 1,000
        </p>
      )}
      {data && <KindFilter label="Filter backlinks" items={cards} value={incoming} onChange={setIncoming} />}
      {data && cards.length === 0 && <p className={section.sectionNote}>No backlinks yet. Issues and pages that link here show up here.</p>}
      {cards.length > 0 && visibleCards.length === 0 && <p className={section.sectionNote}>No matching backlinks.</p>}
      {visibleCards.length > 0 && (
        <ul className={styles.backlinksList} data-testid="backlinks-list">
          {visibleCards.map((c) => (
            <li key={`${c.kind}:${c.id}`}>{c.kind === 'issue' ? <IssueCard orgId={orgId} issue={c.issue} /> : <PageCard orgId={orgId} page={c.page} />}</li>
          ))}
        </ul>
      )}

      {out.length > 0 && (
        <>
          <h2 className={`${styles.panelLabel} ${styles.outLabel}`} id="links-out-label">
            <PageIcon size={14} />
            Links out <b>{visibleOut.length}</b>
          </h2>
          <KindFilter label="Filter links out" items={out} value={outgoing} onChange={setOutgoing} />
          {visibleOut.length === 0 && <p className={section.sectionNote}>No matching links out.</p>}
          <ul className={styles.outList} aria-labelledby="links-out-label" data-testid="links-out">
            {visibleOut.map((o) =>
              o.issue ? (
                <li key={`i:${o.issue.id}`}>
                  <OutIssue orgId={orgId} issue={o.issue} />
                </li>
              ) : o.page ? (
                <li key={`p:${o.page.id}:${o.targetBlockId ?? ''}`}>
                  <Link
                    className={styles.outLink}
                    to="/o/$orgId/page/$pageId"
                    params={{ orgId, pageId: o.page.id }}
                    search={o.targetBlockId ? { heading: o.targetBlockId } : {}}
                  >
                    <PageIcon size={15} />
                    <span className={styles.outName}>{o.page.name}</span>
                    <small>{o.targetBlockId ? `${o.page.path} §` : o.page.path}</small>
                  </Link>
                </li>
              ) : null,
            )}
          </ul>
        </>
      )}
    </aside>
  )
}

function IssueCard({ orgId, issue }: { orgId: string; issue: IssueSummaryJSON }) {
  const done = issue.status.category === 'done'
  return (
    <Link
      className={styles.backlinkCard}
      to="/o/$orgId/issue/$issueKey"
      params={{ orgId, issueKey: issue.key }}
      data-done={done || undefined}
      data-testid="backlink-issue"
      aria-label={`${issue.key} ${issue.title}, ${issue.status.name}`}
    >
      <span className={styles.cardTop}>
        <StatusIcon category={issue.status.category} label={null} />
        <code className={styles.key}>{issue.key}</code>
        <small className={styles.projectName}>{issue.projectName}</small>
      </span>
      <span className={styles.cardTitle} data-testid="backlink-title">{issue.title}</span>
      <span className={styles.cardFoot}>
        <span className={styles.statusPill} data-testid="link-pill" data-category={issue.status.category}>
          {issue.status.name}
        </span>
      </span>
    </Link>
  )
}

function PageCard({ orgId, page }: { orgId: string; page: PageSummaryJSON }) {
  return (
    <Link className={`${styles.backlinkCard} ${styles.pageCard}`} to="/o/$orgId/page/$pageId" params={{ orgId, pageId: page.id }} data-testid="backlink-page">
      <span className={styles.cardTop}>
        <PageIcon size={15} />
        <span className={styles.cardTitle} data-testid="backlink-title">{page.name}</span>
      </span>
      <small className={styles.path}>{page.path}</small>
    </Link>
  )
}

function OutIssue({ orgId, issue }: { orgId: string; issue: IssueSummaryJSON }) {
  const done = issue.status.category === 'done'
  return (
    <Link className={styles.outLink} to="/o/$orgId/issue/$issueKey" params={{ orgId, issueKey: issue.key }} data-done={done || undefined}>
      <StatusIcon category={issue.status.category} label={null} size={15} />
      <code className={styles.key}>{issue.key}</code>
      <span className={styles.outName}>{issue.title}</span>
      {done ? <span className={styles.statusPill} data-testid="link-pill" data-category="done">Done</span> : <small>{issue.projectName}</small>}
    </Link>
  )
}
