import { useQuery } from '@tanstack/react-query'
import { useCanGoBack, useNavigate, useRouter } from '@tanstack/react-router'
import { useCallback, useRef, useState } from 'react'
import { createPortal, flushSync } from 'react-dom'
import { useCanDecided } from '../../data/access'
import { ApiError, isNotFound } from '../../data/client'
import { useKbContext } from '../../data/kbContext'
import { useKb, useKbTree, useKbVersion, usePageAi, usePageMeta } from '../../data/kbHooks'
import { markdownToDoc } from '../../data/paste'
import { useRecordOpened } from '../../data/recents'
import { NucleusEditor } from '../../editor/Editor'
import type { LinkHeading } from '../../editor/links'
import { pageLine } from '../../ui/agentLine'
import { BrandedLoader } from '../../ui/BrandedLoader'
import { useReturnToPlace } from '../../ui/contentBox'
import { copyForAgent } from '../../ui/copyForAgent'
import { requestHeadingFocus } from '../../ui/focus'
import { ItemHeader } from '../../ui/ItemHeader'
import { ItemLayout } from '../../ui/ItemLayout'
import { ItemName } from '../../ui/ItemName'
import { NotFound } from '../../ui/NotFound'
import { PanelToggle } from '../../ui/PanelToggle'
import { RestoreNote } from '../../ui/RestoreNote'
import { useScreenTitle } from '../../ui/screenTitle'
import { useTopBar } from '../../ui/topBar'
import { useSideBeside } from '../../ui/useSideBeside'
import { useSidePanel } from '../../ui/useSidePanel'
import { choicesHeldBy, ChoicesPanel, CopyForAgent, ItemControls, ItemTitle, useEditMode } from '../edit'
import { useEditorFilesFor } from '../files'
import { HistoryPanel, inSidePanel, useOpenVersion } from '../history'
import { BacklinksPanel, useEditorLinksFor } from '../links'
import { ItemMeta } from '../meta'
import { AiBanner, AiMark } from './page/AiBanner'
import { PageOutline, PageOutlineDialog } from './page/PageOutline'
import { KeptNotice, StaleNotice } from './page/PageNotices'
import { PagePath } from './page/PagePath'
import { PageVersionPreview } from './page/PageVersionPreview'
import { SaveStatus } from './page/SaveStatus'
import { usePageChanges } from './page/usePageChanges'
import { usePageDraft } from './page/usePageDraft'
import { usePageOutline } from './page/usePageOutline'
import { usePageVersions } from './page/usePageVersions'
import { peekTitleFocus, takeTitleFocus } from './treeUi'
import styles from './PageScreen.module.css'
import screenState from '../../ui/screenState.module.css'

/** The phone's Back on a page: to where the user came from, else to Today. */
function useGoBack() {
  const { orgId, ws } = useKbContext()
  const router = useRouter()
  const navigate = useNavigate()
  const canGoBack = useCanGoBack()
  return () => {
    requestHeadingFocus()
    if (canGoBack) router.history.back()
    else void navigate({ to: '/o/$orgId/w/$wsId/today', params: { orgId, wsId: ws.id } })
  }
}

/**
 * A KB page (DESIGN Editor & KB): the location path, the page name as the
 * display title, the meta line, the document editor with live link chips and
 * the page and issue pickers, the Save status, and the outline and Backlinks
 * panel beside it (on a tablet over it; below it when narrow, the outline then in the "⋯" menu), or
 * the History panel when open. It opens
 * read-only (a page just created opens in edit mode); in edit mode the title
 * renames the page. Edits, ticked check boxes included, autosave through the
 * command queue; ⌘S saves a version. A stale save pauses autosave, keeps the
 * edits as a version and shows a notice offering Reload or Copy my text. An
 * AI-tagged page says so in a banner. `heading` (a section link's target) is
 * scrolled into view once the editor starts, unless Back returned here or the
 * reader has scrolled on from it since.
 */
export function PageScreen({ pageId, heading, version }: { pageId: string; heading?: string; version?: string }) {
  const { orgId, ws } = useKbContext()
  const kb = useKb()
  const links = useEditorLinksFor(orgId, pageId)
  const files = useEditorFilesFor(orgId, { kind: 'page', id: pageId })
  useKbVersion()
  const meta = usePageMeta(orgId, pageId)
  const aiNote = usePageAi(orgId, pageId) ?? undefined
  // Reopened from cache: the held tree shows at once, and the server is asked again.
  const content = useQuery({ ...kb.pageQuery(orgId, pageId), refetchOnMount: 'always' })
  const { model } = useKbTree(orgId, ws.id)
  // Read-only: no Edit, rename, ticking, Save version or Restore (FR-10).
  // Undecided while the role loads: controls wait, and so does a fresh
  // page's choice to open in edit mode.
  const canEditDecided = useCanDecided(orgId, { workspaceId: ws.id, kbId: ws.kbId })
  const canEdit = canEditDecided ?? false
  const topBar = useTopBar()
  const goBack = useGoBack()
  const side = useSidePanel(pageId)
  const draft = usePageDraft(orgId, pageId)
  const { v, commitTitle } = usePageVersions({ orgId, pageId, canEdit, draft })
  useOpenVersion(v, version, !!content.data, side.show)
  const [fresh] = useState(() => peekTitleFocus(pageId))
  const edit = useEditMode({
    initial: fresh ? canEditDecided : false,
    allowed: canEditDecided !== false,
    canEnter: () => canEdit && !!content.data,
    onEnter: () => v.preview(null),
    onLeave: () => draft.flush(),
  })
  // A refused rename shows under the title; the name has already reverted.
  const onRefused = useCallback(
    (show: (message: string) => void) =>
      kb.onEvent((e) => {
        if (e.kind === 'rejected' && e.id === pageId && !e.create) show(e.message)
      }),
    [kb, pageId],
  )
  const { stale, kept, reload, keepEdits } = usePageChanges({ orgId, pageId, draft, editing: edit.editing })

  // A failed refetch keeps the cached page (offline); a refusal does not.
  const refused = content.error instanceof ApiError && content.error.status >= 400 && content.error.status < 500
  const shown = !!content.data && !refused
  const returned = useReturnToPlace(shown)
  const title = useRef<HTMLHeadingElement>(null)
  const [screen, setScreen] = useState<HTMLElement | null>(null)
  const beside = useSideBeside(screen)
  const outline = usePageOutline(orgId, pageId)
  const [choices, setChoices] = useState<string | null>(null)
  const aiBanner = useRef<HTMLParagraphElement>(null)
  // A name being typed, for the one in the header.
  const [typed, setTyped] = useState<string | null>(null)
  useScreenTitle(shown ? meta?.name : undefined)
  useRecordOpened(orgId, 'page', shown ? pageId : undefined)
  if (content.isPending) return <BrandedLoader />
  if (!shown) {
    if (isNotFound(content.error)) return <NotFound item="page" error={content.error} />
    return (
      <div className={screenState.screenState} data-testid="route">
        This page could not be loaded.
      </div>
    )
  }

  const saved = content.data.content
  const controls = inSidePanel(v, side.shown, side.show)
  // Across the top of the box, above the header (DESIGN components.ai-banner).
  const ai = !!meta && (meta.tag || model?.tagOf(meta.folderId)) === 'ai'
  const banner = ai && <AiBanner ref={aiBanner} phone={!topBar} facts={aiNote} />
  const mark = ai && <AiMark banner={aiBanner} facts={aiNote} />
  // A version in the page's place has headings of its own.
  const outlined = outline.headings.length > 0 && !v.previewId
  const outlineInColumn = outlined && (beside || side.over) && side.shown && !v.open
  // Over the text, the column makes way for the heading that was chosen.
  const toHeading = (id: string) => {
    if (side.over) flushSync(side.close)
    outline.choose(id)
  }
  const more = outlined && !outlineInColumn ? [{ label: 'On this page', run: outline.openList, testId: 'outline-open' }] : []
  // An agent finds what the server has.
  const found = meta && !meta.pending && !meta.failed ? { id: pageId, name: meta.name } : undefined
  const unsaved = !!stale && !stale.clean
  // A heading whose save was refused isn't there. One that is being saved is, by the time it is asked for.
  const copyHeading = found && !unsaved && !kb.saveErrorOf(pageId) ? (h: LinkHeading) => void copyForAgent(pageLine(found, h)) : undefined
  const name = <ItemName name={typed?.trim() || (meta?.name ?? '')} title={title} />

  return (
    <article ref={setScreen} className={styles.screen} data-fill-box="" data-testid="page" aria-labelledby="page-title-label">
      {topBar?.banner && banner && createPortal(banner, topBar.banner)}
      {!topBar && banner}
      <ItemHeader
        onBack={goBack}
        path={<PagePath workspace={ws.name} meta={meta} model={model} short={!topBar} />}
        copy={<CopyForAgent line={found && pageLine(found)} />}
        afterPath={topBar ? <>{mark}{name}</> : <>{name}{mark}</>}
        actions={
          <>
            <SaveStatus pageId={pageId} dirty={draft.dirty} stale={unsaved} updatedAt={meta?.updatedAt} savedVersion={v.saved} />
            <ItemControls edit={edit} canEdit={canEdit} v={controls} paused={!!stale} more={more} />
          </>
        }
        side={<PanelToggle side="right" shown={side.shown} moved={side.over && side.shown} onToggle={side.toggle} />}
      />
      <PageOutlineDialog orgId={orgId} pageId={pageId} outline={outline} />
      <ItemLayout
        testId="page-grid"
        sideTestId="page-side"
        sideShown={side.shown}
        over={side.over ? { onClose: side.close } : undefined}
        side={!meta?.pending && !meta?.failed &&
          (v.open ? (
            <HistoryPanel orgId={orgId} kind="page" itemId={pageId} v={v} />
          ) : (
            <>
              {outlineInColumn && <PageOutline orgId={orgId} pageId={pageId} outline={outline} onChoose={toHeading} />}
              <BacklinksPanel orgId={orgId} pageId={pageId} enabled={side.shown} />
            </>
          ))}
      >
        <div className={styles.pageMain}>
          {stale && <StaleNotice stale={stale} reload={reload} storageFailed={kb.queue.storageFailed} text={() => draft.typed() ?? stale.local ?? saved} onKeep={keepEdits} />}
          {!stale && kept && <KeptNotice version={kept} onOpenHistory={() => controls.setOpen(true)} onDismiss={() => kb.dismissKept(pageId)} />}
          {v.note && <RestoreNote note={v.note} onDismiss={v.dismissNote} />}
          {v.previewId && (
            <div className={styles.contentColumn}>
              <PageVersionPreview orgId={orgId} pageId={pageId} meta={meta} content={saved} model={model} v={controls} />
            </div>
          )}
          <div className={styles.contentColumn} hidden={!!v.previewId}>
            <ItemTitle
              kind="page"
              value={meta?.name ?? ''}
              editing={edit.editing}
              onSave={(name, opts) => kb.renamePage(orgId, pageId, name, opts)}
              onRefused={onRefused}
              commitRef={commitTitle}
              headingRef={title}
              onTyping={setTyped}
              takeSelect={() => takeTitleFocus(pageId)}
              onEnter={() => document.querySelector<HTMLElement>('[data-testid="editor"]')?.focus()}
            />
            <ItemMeta row={meta} testId="page-meta" />
            <ChoicesPanel
              orgId={orgId}
              kind="page"
              id={pageId}
              choices={choices}
              marks={kb.choices}
              canEdit={canEdit}
              unavailable={choicesHeldBy({ stale: !!stale, restoring: v.restoring, unsaved: !draft.dirty && !!kb.saveErrorOf(pageId) })}
              flush={draft.flush}
            />
            <NucleusEditor
              key={`${pageId}:${draft.editorKey}`}
              initial={saved}
              onChange={draft.onChange}
              label="Page content"
              links={links}
              files={files}
              pasteMarkdown={markdownToDoc}
              scrollToBlock={returned || outline.left ? undefined : heading}
              onOutline={outline.setOutline}
              onChoices={setChoices}
              onCopyHeading={copyHeading}
              live
              allowHTMLPreview={!v.previewId}
              readOnly={!edit.editing || v.restoring}
              tickable={canEdit && !stale && !v.restoring}
              focusRequest={edit.focusRequest}
              onExit={edit.leave}
            />
          </div>
        </div>
      </ItemLayout>
    </article>
  )
}
