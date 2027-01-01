import { useState, type MouseEvent } from 'react'
import { Link } from '@tanstack/react-router'
import { useKbContext } from '../../../data/kbContext'
import type { IssueRef, IssueRow, ProjectRow } from '../../../data/issues'
import { useIssueDetail, useIssues } from '../../../data/issuesHooks'
import { useRecordOpened } from '../../../data/recents'
import { useReturnToPlace } from '../../../ui/contentBox'
import { ItemHeader, ItemPath } from '../../../ui/ItemHeader'
import { ItemLayout } from '../../../ui/ItemLayout'
import { ItemName } from '../../../ui/ItemName'
import { PanelToggle } from '../../../ui/PanelToggle'
import { RestoreNote } from '../../../ui/RestoreNote'
import { useScreenTitle } from '../../../ui/screenTitle'
import { useIsPhone } from '../../../ui/useIsPhone'
import { useSidePanel } from '../../../ui/useSidePanel'
import { useEditMode } from '../../edit'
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

/** A click that opens a new tab or window: this one stays where it is. */
const opensElsewhere = (e: MouseEvent) => e.metaKey || e.ctrlKey || e.shiftKey

/**
 * One open issue: its header with the path to the project, the steps to its
 * neighbours (J/K) and the actions; `Esc` goes back (phone: one line with Back,
 * the actions in its "⋯" menu), the main column (title, meta, description in the editor with autosave; ⌘S saves a version), and the attribute sidebar (phone: a row of
 * chips), or the History panel when open; the comment box stays at the bottom. Title and description open
 * read-only; the Edit button or `E` edits them.
 */
export function IssueView({ issue, project, version, server, flash, flashArrow }: { flash?: 1 | -1; flashArrow: (direction: 1 | -1) => void; issue: IssueRow; project: ProjectRow; version?: string; server?: IssueRef }) {
  const { orgId } = useKbContext()
  const issues = useIssues()
  const phone = useIsPhone()
  const list = useProjectIssues(orgId, project.id)
  const steps = useIssueSteps(orgId, issue, project, flashArrow)
  const side = useSidePanel()
  const { canEdit, editRefused, canAdmin, canTrash, userId } = useIssueRights(orgId, issue, project)
  const detail = useIssueDetail(orgId, issue.id)
  // Versions, links and comments exist only for issues the server confirmed.
  const confirmed = !!issue.key && !issue.pending && !issue.failed
  const { v, commitTitle, flushDescription, descriptionKey } = useIssueVersions({ orgId, issueId: issue.id, confirmed, canEdit })
  useReturnToPlace(true)
  const heading = useFocusOnOpen(issue.id)
  // A title being typed, for the name in the header.
  const [typed, setTyped] = useState<string | null>(null)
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
  // Where the description puts its save state and actions: the header.
  const [actions, setActions] = useState<HTMLDivElement | null>(null)

  const { subs, descendants, parent, parentOptions } = issueFamily({ issues, orgId, issue, server, rows: list.rows, complete: list.complete })
  const status = project.statuses?.find((s) => s.id === issue.statusId)
  const attributes = { issue, project, canEdit, picker, setPicker, choose, error, parent, parentOptions }
  const composer = confirmed && canEdit
  const historyShown = v.open && confirmed
  const history = <HistoryPanel orgId={orgId} kind="issue" itemId={issue.id} v={v} />
  // The server gives the key: none until it has the issue.
  const key = issue.key ? [{ name: issue.key, shown: <span data-testid="issue-key">{issue.key}</span>, isKey: true }] : []
  const toProject = (
    <Link className={styles.toProject} to="/o/$orgId/p/$projectKey" params={{ orgId, projectKey: project.keyPrefix }} search={steps.listSearch} onClick={(e) => !opensElsewhere(e) && steps.onLeave()}>
      {project.name}
    </Link>
  )
  const trash = useIssueTrash({ orgId, workspaceId: project.workspaceId, issue, subIssues: subs.length, descendants, admin: canAdmin, userId, onTrashed: steps.toList })
  const more = confirmed && canTrash ? [trash.action] : []

  return (
    <article className={styles.view} data-fill-box="" data-testid="issue-view" aria-labelledby="issue-title">
      {/* On the phone the key stands over the title: beside four buttons there is no room for it (FEN-330). */}
      <ItemHeader
        path={!phone && <ItemPath steps={[{ name: project.name, shown: toProject }, ...key]} testId="issue-keyline" />}
        afterPath={<ItemName name={typed?.trim() || issue.title} title={heading} />}
        steps={<IssueSteps steps={steps} flash={flash} />}
        actionsRef={setActions}
        side={<PanelToggle side="right" shown={side.shown} onToggle={side.toggle} />}
      />
      {trash.confirm}

      <ItemLayout
        testId="issue-layout"
        sideTestId="issue-side"
        sideShown={side.shown}
        barBelow={composer}
        side={phone ? undefined : historyShown ? history : <aside className={styles.attributes} aria-label="Attributes"><AttributeSidebar {...attributes} /></aside>}
      >
        <div className={styles.main}>
          {phone && key.length > 0 && <div className={styles.keyline}><ItemPath steps={key} testId="issue-keyline" /></div>}
          <IssueHead orgId={orgId} issue={issue} editing={edit.editing} commitRef={commitTitle} headingRef={heading} onTyping={setTyped} />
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
          {confirmed && <Timeline orgId={orgId} issueId={issue.id} revision={issue.revision} />}
          {phone && side.shown && historyShown && <div data-side-panel="">{history}</div>}
        </div>
      </ItemLayout>
      {composer && <CommentComposer orgId={orgId} issueId={issue.id} pinned={!edit.editing} />}
    </article>
  )
}
