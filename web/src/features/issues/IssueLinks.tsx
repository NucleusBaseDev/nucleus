import { Link } from '@tanstack/react-router'
import { useEffect, useMemo, useRef, useState } from 'react'
import { createPortal } from 'react-dom'
import type { IssueSummaryJSON, LinkType, TypedLinkJSON } from '../../data/client'
import { useProjectCatalogs } from '../../data/issuesHooks'
import { useIssueLinks, useLinks } from '../../data/linksHooks'
import { LinkPicker } from '../../editor/LinkPicker'
import { announce } from '../../ui/announce'
import { CloseIcon, PlusIcon } from '../../ui/icons'
import { IssueLine } from '../../ui/IssueLine'
import { useEditorLinksFor } from '../links'
import { PickerMenu } from '../../ui/PickerMenu'
import { buttonLook } from '../../ui/buttonLook'
import { IconButton } from '../../ui/Button'
import { useAddButton } from '../../ui/useAddButton'
import { useHeld } from '../../ui/useHeld'
import section from '../../ui/itemSection.module.css'
import rowNote from '../../ui/rowNote.module.css'
import rows from '../../ui/rows.module.css'
import styles from './IssueLinks.module.css'

/** A relation as the user picks it: the stored type, and whether this issue is its target. */
type Relation = { word: string; type: LinkType; reverse: boolean }

/** The relations in display order (AD-29: the inverse words are computed, never stored). */
const RELATIONS: Relation[] = [
  { word: 'blocks', type: 'blocks', reverse: false },
  { word: 'is blocked by', type: 'blocks', reverse: true },
  { word: 'duplicates', type: 'duplicates', reverse: false },
  { word: 'is duplicated by', type: 'duplicates', reverse: true },
  { word: 'relates to', type: 'relates', reverse: false },
]

const capital = (s: string) => s[0].toUpperCase() + s.slice(1)

/**
 * The issue view's Links (FR-43): this issue's typed links to other issues,
 * grouped by how they read from here ("blocks", "is blocked by", …), each
 * opening the other issue. Editors add one by choosing the relation, then
 * the issue (by key or title), and remove one with ×. A refusal (a link
 * already there, no access) shows its reason here. Without any, only its add
 * button shows, in `line` (FEN-328).
 */
export function IssueLinks({ orgId, issue, canEdit, line }: { orgId: string; issue: IssueSummaryJSON; canEdit: boolean; line: HTMLElement | null }) {
  const q = useIssueLinks(orgId, issue.id)
  const links = useLinks()
  const editorLinks = useEditorLinksFor(orgId)
  const [menu, setMenu] = useState(false)
  const [relation, setRelation] = useState<Relation | null>(null)
  const [error, setError] = useState<string | null>(null)
  const chosen = useRef<Relation | null>(null)
  const typed = useMemo(() => q.data?.typed ?? [], [q.data])
  // An open menu or picker keeps its place when someone else adds the first link.
  const some = useHeld(typed.length > 0 || !!error || q.isError, menu || !!relation)
  // Focus returns to "Link issue" (the menu's trigger) after a pick or a cancel.
  const { props: button, focus: focusAdd } = useAddButton(some)
  const projectOf = useProjectCatalogs(orgId, typed.map((l) => l.issue.projectId))

  useEffect(
    () =>
      links.onEvent((e) => {
        if (!e.typed || (e.issueId !== issue.id && e.pageId !== issue.id)) return
        // Name the end that is not this issue.
        const other = e.issueId === issue.id ? e.name : (e.issueName ?? 'issue')
        const text = e.unlink ? `Couldn’t remove the link to ${other}. ${e.message}` : `Couldn’t link ${other}. ${e.message}`
        setError(text)
        announce(text, 'assertive')
      }),
    [links, issue.id],
  )

  const groups = RELATIONS.map((r) => ({ word: r.word, items: typed.filter((l) => l.type === r.word) })).filter((g) => g.items.length)

  const pick = (other: IssueSummaryJSON) => {
    const r = relation
    setRelation(null)
    if (!r) return
    setError(null)
    if (r.reverse) links.linkIssues(orgId, other, issue, r.type)
    else links.linkIssues(orgId, issue, other, r.type)
    announce(`${issue.key} ${r.word} ${other.key}`)
    focusAdd()
  }
  const remove = (l: TypedLinkJSON) => {
    setError(null)
    links.unlinkIssues(orgId, issue.id, l)
    announce(`Removed link to ${l.issue.key}`)
    focusAdd()
  }

  const add = canEdit && (
    <span {...button}>
      <PickerMenu
        label="Relation"
        testId="link-relation-menu"
        options={RELATIONS.map((r) => ({ value: r.word, name: capital(r.word) }))}
        current=""
        onChoose={(word) => (chosen.current = RELATIONS.find((r) => r.word === word) ?? null)}
        // The issue picker opens once the menu has closed, so focus moving back to "Link issue" doesn't close it.
        onCloseAutoFocus={(e) => {
          const r = chosen.current
          chosen.current = null
          if (r) {
            e.preventDefault()
            setRelation(r)
          }
        }}
        open={menu}
        onOpenChange={setMenu}
        align={some ? 'end' : 'start'}
        triggerProps={{ className: buttonLook('quiet', some ? 'small' : 'normal'), 'data-testid': 'link-issue' }}
      >
        <PlusIcon size={14} /> Link issue
      </PickerMenu>
    </span>
  )
  const picker = relation && canEdit && (
    <LinkPicker
      className={some ? section.pickerPanel : section.pickerUnderLine}
      mode="issue"
      heading={`${issue.key} ${relation.word}…`}
      links={editorLinks}
      exclude={new Set([issue.id])}
      onPick={(p) => {
        if (p.kind !== 'issue') return
        const i = p.issue
        pick({ id: i.id, key: i.key, title: i.title, projectId: '', projectName: i.projectName, status: { id: '', name: i.statusName, category: i.category } })
      }}
      onClose={(how) => {
        setRelation(null)
        if (how === 'cancel') focusAdd()
      }}
    />
  )
  if (!some) return q.isLoading ? null : line && createPortal(<>{add}{picker}</>, line)
  return (
    <section className={section.itemSection} aria-labelledby="issue-links-label" data-testid="issue-links">
      <div className={section.sectionHead}>
        <h2 className={section.sectionLabel} id="issue-links-label">
          Links <span className={section.sectionCount}>{typed.length}</span>
        </h2>
        <span className={section.sectionAdd}>{add}</span>
      </div>
      {picker && <div className={section.pickerPlace}>{picker}</div>}
      {error && (
        <p className={`${rowNote.note} ${rowNote.error}`} role="status" data-testid="issue-link-error">
          {error}
        </p>
      )}
      {q.isError && <p className={section.sectionNote}>Links could not be loaded.</p>}
      {groups.map((g) => (
        <div key={g.word} className={styles.group} data-testid="issue-link-group">
          <h3 className={styles.word}>{capital(g.word)}</h3>
          <ul className={rows.rows}>
            {g.items.map((l) => (
              <li key={l.linkId} className={rows.row} data-testid="issue-link">
                <IssueLine
                  issueKey={l.issue.key}
                  title={l.issue.title}
                  status={projectOf(l.issue.projectId)?.statuses?.find((s) => s.id === l.issue.status.id) ?? l.issue.status}
                  statuses={projectOf(l.issue.projectId)?.statuses}
                  open={(main) => <Link {...main} to="/o/$orgId/issue/$issueKey" params={{ orgId, issueKey: l.issue.key }} aria-label={`${issue.key} ${g.word} ${l.issue.key}: ${l.issue.title}`} />}
                  tail={canEdit && (
                    <IconButton size="small" className={section.removeButton} aria-label={`Remove link: ${g.word} ${l.issue.key}`} onClick={() => remove(l)} data-testid="issue-link-remove">
                      <CloseIcon size={12} />
                    </IconButton>
                  )}
                />
              </li>
            ))}
          </ul>
        </div>
      ))}
    </section>
  )
}
