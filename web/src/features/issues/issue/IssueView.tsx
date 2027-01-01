import { useState } from 'react'
import { createPortal } from 'react-dom'
import { useKbContext } from '../../../data/kbContext'
import type { IssueRef, IssueRow, ProjectRow } from '../../../data/issues'
import { useIssueDetail, useIssues } from '../../../data/issuesHooks'
import { useRecordOpened } from '../../../data/recents'
import { MoreMenu } from '../../../ui/MoreMenu'
import { PanelToggle } from '../../../ui/PanelToggle'
import { ProjectTile } from '../../../ui/ProjectTile'
import { RestoreNote } from '../../../ui/RestoreNote'
import { useScreenTitle } from '../../../ui/screenTitle'
import { useTopBar } from '../../../ui/topBar'
import { useIsPhone } from '../../../ui/useIsPhone'
import { useSidePanel } from '../../../ui/useSidePanel'
import { ItemActions, ItemBar, useEditMode } from '../../edit'
import { HistoryPanel, inSidePanel, useOpenVersion } from '../../history'
import { LinkedPages } from '../../links'
import { IssueLinks } from '../IssueLinks'
import { SubIssues } from '../SubIssues'
import { CommentComposer, Timeline } from '../Timeline'
import { useIssueTrash } from '../useIssueTrash'
import { AttributeChips, AttributeSidebar } from './Attributes'
import { issueFamily } from './family'
import { IssueDescription } from './IssueDescription'
import { IssueHead } from './IssueHead'
import { IssueSteps } from './IssueSteps'
import { IssueVersionPreview } from './IssueVersionPreview'
import { useAttributeEdits } from './useAttributeEdits'
import { useAttributePicker } from './useAttributePicker'
import { useFocusOnOpen } from './useFocusOnOpen'
import { useIssueCommands } from './useIssueCommands'
import { useIssueRights } from './useIssueRights'
import { useIssueSteps } from './useIssueSteps'
import { useIssueVersions } from './useIssueVersions'
import { useLoadRemainingPages, useProjectIssues } from './useProjectIssues'
import styles from './IssueView.module.css'

/**
 * One open issue: a top bar with Back (`Esc`), the position in the list with
 * J/K and the actions (phone: one line, the actions in its "⋯" menu, and the
 * comment box pinned at the bottom), the main column (key line, title, meta, description in the editor with
 * autosave; ⌘S saves a version), and the attribute sidebar (phone: a row of
 * chips), or the History panel when open. Title and description open
 * read-only; the Edit button or `E` edits them.
 */
export function IssueView({ issue, project, version, server, flash, flashArrow }: { flash?: 1 | -1; flashArrow: (direction: 1 | -1) => void; issue: IssueRow; project: ProjectRow; version?: string; server?: IssueRef }) {
  const { orgId } = useKbContext()
  const issues = useIssues()
  const phone = useIsPhone()
  const topBar = useTopBar()
  const list = useProjectIssues(orgId, project.id)
  const steps = useIssueSteps(orgId, issue, project, flashArrow)
  const side = useSidePanel()
  const { canEdit, editRefused, canAdmin, canTrash, userId } = useIssueRights(orgId, issue, project)
  const detail = useIssueDetail(orgId, issue.id)
  // Versions, links and comments exist only for issues the server confirmed.
  const confirmed = !!issue.key && !issue.pending && !issue.failed
  const { v, commitTitle, flushDescription, descriptionKey } = useIssueVersions({ orgId, issueId: issue.id, confirmed, canEdit })
  const heading = useFocusOnOpen(issue.id)
  const { choose, error } = useAttributeEdits(orgId, issue, project, list.rows)
  useLoadRemainingPages(orgId, project.id, list.query)
  const { picker, setPicker, open: openPicker } = useAttributePicker({ issue, project, canEdit, showPanel: side.show })
  useIssueCommands({ go: steps.go, canEdit, openPicker })
  const edit = useEditMode({
    canEnter: () => canEdit && !!detail,
    allowed: !editRefused,
    onEnter: () => v.preview(null),
    onLeave: () => flushDescription.current(),
    onBack: steps.back,
  })
  const controls = inSidePanel(v, side.shown, side.show)
  useScreenTitle(issue.key ? `${issue.key} ${issue.title}` : issue.title)
  useOpenVersion(v, version, confirmed, side.show)
  useRecordOpened(orgId, 'issue', confirmed ? issue.id : undefined)
  // Where the description puts its save state and actions: the top row (phone: the item bar).
  const [actions, setActions] = useState<HTMLDivElement | null>(null)

  const { subs, descendants, parent, parentOptions } = issueFamily({ issues, orgId, issue, server, rows: list.rows, complete: list.complete })
  const status = project.statuses?.find((s) => s.id === issue.statusId)
  const attributes = { issue, project, canEdit, picker, setPicker, choose, error, parent, parentOptions }
  const historyShown = v.open && confirmed
  const history = <HistoryPanel orgId={orgId} kind="issue" itemId={issue.id} v={v} />
  const sideToggle = <PanelToggle side="right" shown={side.shown} onToggle={side.toggle} />
  const nav = <IssueSteps project={project} steps={steps} flash={flash} />
  const keyline = (
    <p className={styles.keyline} data-keep-width="" data-testid="issue-keyline">
      <ProjectTile projectId={project.id} size={16} />
      <span data-testid="issue-key">{issue.key}</span>
    </p>
  )
  const actionSlot = <ItemActions ref={setActions} />
  const trash = useIssueTrash({ orgId, workspaceId: project.workspaceId, issue, subIssues: subs.length, descendants, admin: canAdmin, userId, onTrashed: steps.toList })
  const more = confirmed && canTrash ? [trash.action] : []

  return (
    <article className={styles.view} data-testid="issue-view" aria-labelledby="issue-title">
      {topBar?.start && createPortal(keyline, topBar.start)}
      {topBar?.end &&
        createPortal(
          <>
            <div className={styles.nav}>{nav}</div>
            {actionSlot}
          </>,
          topBar.end,
        )}
      {topBar?.side && createPortal(sideToggle, topBar.side)}
      {!phone && actions && createPortal(<MoreMenu actions={more} />, actions)}
      {trash.confirm}
      {!topBar && (
        <ItemBar>
          {nav}
          {actionSlot}
          {sideToggle}
        </ItemBar>
      )}

      <div className={styles.layout} data-testid="issue-layout" data-side-hidden={!side.shown || undefined}>
        <div className={styles.main}>
          {!topBar && keyline}
          <IssueHead orgId={orgId} issue={issue} editing={edit.editing} commitRef={commitTitle} headingRef={heading} />
          {phone && side.shown && (
            <div data-side-panel="">
              <AttributeChips {...attributes} />
            </div>
          )}
          {v.note && <RestoreNote note={v.note} onDismiss={v.dismissNote} />}
          <IssueDescription key={descriptionKey} orgId={orgId} issueId={issue.id} v={controls} flushRef={flushDescription} confirmed={confirmed} edit={edit} actions={actions} more={more} canEdit={canEdit}>
            {v.previewId && detail && <IssueVersionPreview orgId={orgId} issue={issue} project={project} server={server} description={detail.description} v={v} />}
          </IssueDescription>
          {confirmed && <SubIssues orgId={orgId} issue={issue} project={project} subs={subs} trail={steps.trail} canEdit={canEdit} />}
          {confirmed && issue.key && (
            <IssueLinks
              orgId={orgId}
              issue={{ id: issue.id, key: issue.key, title: issue.title, projectId: project.id, projectName: project.name, status: { id: status?.id ?? '', name: status?.name ?? '', category: status?.category ?? 'unstarted' } }}
              canEdit={canEdit}
            />
          )}
          {confirmed && <LinkedPages orgId={orgId} issueId={issue.id} canEdit={canEdit} />}
          {confirmed && <Timeline orgId={orgId} issueId={issue.id} revision={issue.revision} composer={canEdit && !phone} />}
          {phone && side.shown && historyShown && <div data-side-panel="">{history}</div>}
        </div>
        {!phone && (
          <div className={styles.sideWrap} data-side-panel="" data-testid="issue-side" inert={!side.shown}>
            {historyShown && <div className={styles.side}>{history}</div>}
            {!historyShown && (
              <aside className={styles.side} aria-label="Attributes">
                <AttributeSidebar {...attributes} />
              </aside>
            )}
          </div>
        )}
      </div>
      {phone && confirmed && canEdit && <CommentComposer orgId={orgId} issueId={issue.id} pinned={!edit.editing} />}
    </article>
  )
}
