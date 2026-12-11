import { Link } from '@tanstack/react-router'
import { useEffect, useMemo, useRef, useState } from 'react'
import type { LinkedPageJSON, TitlesJSON } from '../../data/client'
import { linksKeys, sortByLinked } from '../../data/links'
import { usePageEditor } from '../../data/access'
import { useIssueLinks, useLinks, useTitleIndex } from '../../data/linksHooks'
import { useQueryClient } from '@tanstack/react-query'
import { LinkPicker } from '../../editor/LinkPicker'
import type { LinkPage } from '../../editor/links'
import { announce } from '../../ui/announce'
import { CloseIcon, PageIcon } from '../../ui/icons'
import { LinkGlyph } from './LinkGlyph'
import { useEditorLinksFor } from './editorLinks'
import './links.css'

type Chip = LinkedPageJSON & { dir: 'out' | 'in' }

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
 */
export function LinkedPages({ orgId, issueId, canEdit }: { orgId: string; issueId: string; canEdit: boolean }) {
  const q = useIssueLinks(orgId, issueId)
  const links = useLinks()
  const qc = useQueryClient()
  const editorLinks = useEditorLinksFor(orgId)
  const [picking, setPicking] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const button = useRef<HTMLButtonElement>(null)
  const index = useTitleIndex(orgId)
  const editsPagesIn = usePageEditor(orgId)
  // undefined while roles load: the picker still offers the page (the server
  // judges), and a remove control waits.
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

  const chips: Chip[] = useMemo(() => {
    if (!q.data) return []
    const out = sortByLinked(q.data.outgoing, 'newest').map((p): Chip => ({ ...p, dir: 'out' }))
    const outIds = new Set(out.map((p) => p.id))
    const inc = sortByLinked(q.data.incoming, 'newest')
      .filter((p) => !outIds.has(p.id))
      .map((p): Chip => ({ ...p, dir: 'in' }))
    return [...out, ...inc]
  }, [q.data])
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
    button.current?.focus()
  }

  return (
    <section className="linked-pages" aria-labelledby="linked-pages-label" data-testid="linked-pages">
      <div className="linked-pages-head">
        <h2 className="issue-section-label" id="linked-pages-label">
          Linked pages <code>{chips.length}</code>
        </h2>
        {canEdit && <button
          ref={button}
          type="button"
          className="btn-ghost btn-small linked-pages-add"
          aria-haspopup="listbox"
          aria-expanded={picking}
          onClick={() => setPicking((p) => !p)}
          data-testid="link-page"
        >
          <LinkGlyph size={13} /> Link page
        </button>}
      </div>
      {picking && canEdit && (
        <div className="linked-pages-picker">
          <LinkPicker
            mode="page"
            links={editorLinks}
            exclude={explicit}
            allow={(id) => pageEditable(id) !== false}
            onPick={(p) => p.kind !== 'issue' && pick(p.page)}
            onClose={(how) => {
              setPicking(false)
              if (how === 'cancel') button.current?.focus()
            }}
          />
        </div>
      )}
      {error && (
        <p className="row-note row-error" role="status" data-testid="link-error">
          {error}
        </p>
      )}
      {q.isError && <p className="backlinks-note">Linked pages could not be loaded.</p>}
      {q.data?.truncated && <p className="backlinks-note">Showing first 1,000</p>}
      {q.data && chips.length === 0 && !picking && <p className="backlinks-note">No linked pages yet.</p>}
      {chips.length > 0 && (
        <ul className="page-chips" data-testid="linked-page-chips">
          {chips.map((c) => {
            const dirText = c.dir === 'out' ? (both.has(c.id) ? 'links to and from' : 'links to') : 'linked from'
            return (
              <li key={c.id} className="page-chip" data-dir={c.dir} data-explicit={(c.dir === 'out' && c.explicit) || undefined} data-testid="linked-page">
                <Link className="page-chip-link" to="/o/$orgId/page/$pageId" params={{ orgId, pageId: c.id }} aria-label={`${c.name}, ${dirText}`}>
                  <span className="page-chip-dir" aria-hidden="true" title={dirText}>
                    {c.dir === 'out' ? (both.has(c.id) ? '⇄' : '→') : '←'}
                  </span>
                  <PageIcon size={14} />
                  <span>{c.name}</span>
                  {c.path && <small>{c.path}</small>}
                </Link>
                {c.dir === 'out' && c.explicit && canEdit && pageEditable(c.id, c.workspaceId) === true && (
                  <button
                    type="button"
                    className="page-chip-remove"
                    aria-label={`Remove link to ${c.name}`}
                    onClick={() => {
                      setError(null)
                      links.unlinkIssuePage(orgId, issueId, c.id)
                      announce(`Removed link to ${c.name}`)
                      button.current?.focus()
                    }}
                  >
                    <CloseIcon size={12} />
                  </button>
                )}
              </li>
            )
          })}
        </ul>
      )}
    </section>
  )
}
