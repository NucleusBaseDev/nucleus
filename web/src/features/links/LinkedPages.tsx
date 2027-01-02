import { Link } from '@tanstack/react-router'
import { useEffect, useMemo, useState } from 'react'
import { createPortal } from 'react-dom'
import type { TitlesJSON } from '../../data/client'
import { linkedPages, linksKeys } from '../../data/links'
import { usePageEditor } from '../../data/access'
import { useIssueLinks, useLinks, useTitleIndex } from '../../data/linksHooks'
import { useQueryClient } from '@tanstack/react-query'
import { LinkPicker } from '../../editor/LinkPicker'
import type { LinkPage } from '../../editor/links'
import { Button, IconButton } from '../../ui/Button'
import { announce } from '../../ui/announce'
import { CloseIcon, PageIcon, PlusIcon } from '../../ui/icons'
import { useAddButton } from '../../ui/useAddButton'
import { useHeld } from '../../ui/useHeld'
import { useEditorLinksFor } from './editorLinks'
import section from '../../ui/itemSection.module.css'
import rowNote from '../../ui/rowNote.module.css'
import styles from './LinkedPages.module.css'

/**
 * The issue view's "Linked pages" (DESIGN Issue view; `mockups/key-issue.html`):
 * chips for the pages this issue links to (its description and its explicit
 * links) and the pages linking to it, each marked with its direction.
 * "Link page" opens the page picker and links the page explicitly; an
 * explicit link has a remove (×) control. Links from the description are
 * edited there, so they have none. Linking and unlinking change both the
 * issue and the page, so they need Editor on both (FR-10): without it on
 * the issue there is no "Link page" and no remove; the picker offers only
 * pages the user may edit, and a link to any other page has no remove.
 * Without any page, only "Link page" shows, in `line` (FEN-328).
 */
export function LinkedPages({ orgId, issueId, canEdit, line }: { orgId: string; issueId: string; canEdit: boolean; line: HTMLElement | null }) {
  const q = useIssueLinks(orgId, issueId)
  const links = useLinks()
  const qc = useQueryClient()
  const editorLinks = useEditorLinksFor(orgId)
  const [picking, setPicking] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const index = useTitleIndex(orgId)
  const editsPagesIn = usePageEditor(orgId)
  // While roles load, both linking and removing wait for edit access.
  const pageEditable = (pageId: string, workspaceId?: string): boolean | undefined => {
    const ws = workspaceId || index?.pages.get(pageId)?.workspaceId
    return ws ? editsPagesIn(ws) : undefined
  }

  useEffect(
    () =>
      links.onEvent((e) => {
        if (e.issueId !== issueId || e.typed) return
        const text = e.unlink ? `Couldn’t remove the link to ${e.name}. ${e.message}` : `Couldn’t link ${e.name}. ${e.message}`
        setError(text)
        announce(text, 'assertive')
      }),
    [links, issueId],
  )

  const chips = useMemo(() => (q.data ? linkedPages(q.data) : []), [q.data])
  // An open picker keeps its place when someone else adds the first link.
  const some = useHeld(chips.length > 0 || !!error || q.isError, picking)
  const { props: button, focus: focusAdd } = useAddButton(some)
  const both = useMemo(() => new Set(q.data?.incoming.map((p) => p.id) ?? []), [q.data])
  const explicit = useMemo(() => new Set(q.data?.outgoing.filter((p) => p.explicit).map((p) => p.id) ?? []), [q.data])

  const pick = (picked: LinkPage) => {
    setPicking(false)
    setError(null)
    // The index row has the page's workspace and folder; the picked one is enough to show it until the server answers.
    const page = qc.getQueryData<TitlesJSON>(linksKeys.titles(orgId))?.pages.find((p) => p.id === picked.id) ?? {
      ...picked,
      workspaceId: '',
      folderId: '',
    }
    links.linkIssuePage(orgId, issueId, page)
    announce(`Linked ${page.name}`)
    focusAdd()
  }

  const add = canEdit && (
    <span {...button}>
      <Button kind="quiet" size={some ? 'small' : 'normal'} aria-haspopup="listbox" aria-expanded={picking} onClick={() => setPicking((p) => !p)} data-testid="link-page">
        <PlusIcon size={14} /> Link page
      </Button>
    </span>
  )
  const picker = picking && canEdit && (
    <LinkPicker
      className={some ? section.pickerPanel : section.pickerUnderLine}
      mode="page"
      links={editorLinks}
      exclude={explicit}
      allow={(id) => pageEditable(id) === true}
      onPick={(p) => p.kind !== 'issue' && pick(p.page)}
      onClose={(how) => {
        setPicking(false)
        if (how === 'cancel') focusAdd()
      }}
    />
  )
  if (!some) return q.isLoading ? null : line && createPortal(<>{add}{picker}</>, line)
  return (
    <section className={section.itemSection} aria-labelledby="linked-pages-label" data-testid="linked-pages">
      <div className={section.sectionHead}>
        <h2 className={section.sectionLabel} id="linked-pages-label">
          Linked pages <span className={section.sectionCount}>{chips.length}</span>
        </h2>
        <span className={section.sectionAdd}>{add}</span>
      </div>
      {picker && <div className={section.pickerPlace}>{picker}</div>}
      {error && (
        <p className={`${rowNote.note} ${rowNote.error}`} role="status" data-testid="link-error">
          {error}
        </p>
      )}
      {q.isError && <p className={section.sectionNote}>Linked pages could not be loaded.</p>}
      {q.data?.truncated && <p className={section.sectionNote}>Showing first 1,000</p>}
      {chips.length > 0 && (
        <ul className={styles.pageChips} data-testid="linked-page-chips">
          {chips.map((c) => {
            const dirText = c.dir === 'out' ? (both.has(c.id) ? 'links to and from' : 'links to') : 'linked from'
            return (
              <li key={c.id} className={styles.pageChip} data-dir={c.dir} data-explicit={(c.dir === 'out' && c.explicit) || undefined} data-testid="linked-page">
                <Link className={styles.chipLink} to="/o/$orgId/page/$pageId" params={{ orgId, pageId: c.id }} aria-label={`${c.name}, ${dirText}`}>
                  <span className={styles.direction} aria-hidden="true" title={dirText}>
                    {c.dir === 'out' ? (both.has(c.id) ? '⇄' : '→') : '←'}
                  </span>
                  <PageIcon size={14} />
                  <span>{c.name}</span>
                  {c.path && <small>{c.path}</small>}
                </Link>
                {c.dir === 'out' && c.explicit && canEdit && pageEditable(c.id, c.workspaceId) === true && (
                  <IconButton
                    size="small"
                    className={section.removeButton}
                    aria-label={`Remove link to ${c.name}`}
                    onClick={() => {
                      setError(null)
                      links.unlinkIssuePage(orgId, issueId, c.id)
                      announce(`Removed link to ${c.name}`)
                      focusAdd()
                    }}
                  >
                    <CloseIcon size={12} />
                  </IconButton>
                )}
              </li>
            )
          })}
        </ul>
      )}
    </section>
  )
}
