import { useCallback, useRef, useState, type MouseEvent } from 'react'
import { Link } from '@tanstack/react-router'
import { useKbContext } from '../../../data/kbContext'
import type { IssueRef, IssueRow, ProjectRow } from '../../../data/issues'
import { useIssueDetail, useIssues } from '../../../data/issuesHooks'
import { useRecordOpened } from '../../../data/recents'
import { useReturnToPlace } from '../../../ui/contentBox'
import { issueLine } from '../../../ui/agentLine'
import { ItemHeader, ItemPath } from '../../../ui/ItemHeader'
import { ItemLayout } from '../../../ui/ItemLayout'
import { ItemName } from '../../../ui/ItemName'
import { PanelToggle } from '../../../ui/PanelToggle'
import { RestoreNote } from '../../../ui/RestoreNote'
import { useScreenTitle } from '../../../ui/screenTitle'
import { useIsPhone } from '../../../ui/useIsPhone'
import { useSidePanel } from '../../../ui/useSidePanel'
import { CopyForAgent, useEditMode } from '../../edit'
import { HistoryPanel, inSidePanel, useOpenVersion } from '../../history'
import { LinkedPages } from '../../links'
import { CheckBar } from '../check/CheckBar'
import { CheckLine } from '../check/CheckLine'
import { waitsForPerson } from '../check/statuses'
import { IssueLinks } from '../IssueLinks'
import { AddLine } from '../AddLine'
import { SubIssues } from '../SubIssues'
import { CommentComposer, Timeline } from '../Timeline'
import { useAddLine } from '../useAddLine'
import { useIssueTrash } from '../useIssueTrash'
import { AttributeSheet, AttributeSidebar, ErrorNote, StatusAbove } from './Attributes'
import { issueFamily } from './family'
import { IssueDescription } from './IssueDescription'
import { IssueHead } from './IssueHead'
import { IssueNavigationStatus } from './IssueNavigationStatus'
import { IssueSteps } from './IssueSteps'
import { IssueVersionPreview } from './IssueVersionPreview'
import { stepActions } from './stepActions'
import { useAttributeEdits } from './useAttributeEdits'
import type { FoldMemory } from './useFoldedFields'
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
 * neighbours (J/K) and the actions; `Esc` goes back (phone: Back, the key and Copy for agent,
 * the rest in the "⋯" menu), the main column (title, meta, description in the editor with autosave; ⌘S saves a version), and the attribute sidebar, with the status and its next step first (phone: those two over the title, the rest in a
 * sheet from "⋯"), or the History panel when open; the comment box stays at the bottom, or Accept and Send back when the issue waits for a person. Title and description open
 * read-only; the Edit button or `E` edits them.
 */
export function IssueView({ issue, project, version, server, flash, flashArrow }: { flash?: 1 | -1; flashArrow: (direction: 1 | -1) => void; issue: IssueRow; project: ProjectRow; version?: string; server?: IssueRef }) {
  const { orgId } = useKbContext()
  const issues = useIssues()
  const phone = useIsPhone()
  const list = useProjectIssues(orgId, project.id)
  const steps = useIssueSteps(orgId, issue, project, flashArrow)
  const side = useSidePanel(issue.id)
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
  const status = project.statuses?.find((s) => s.id === issue.statusId)
  // What an issue that waits for a person is opened for: to check it (DESIGN Issue view, Check screen).
  const waiting = waitsForPerson(status) ? status : undefined
  // Phone: two buttons for who may press them. Accept is the next step of an issue that waits.
  const statusAbove = phone && canEdit && !waiting
  const [attributesOpen, setAttributesOpen] = useState(false)
  if (attributesOpen && !phone) setAttributesOpen(false)
  const afterOpening = useRef<(() => void) | null>(null)
  const showAttributes = (then: () => void) => {
    if (!phone) {
      side.show()
      return then()
    }
    if (attributesOpen) return then()
    // The sheet takes the focus as it opens, which would close the picker: it follows.
    afterOpening.current = then
    setAttributesOpen(true)
  }
  const attributesOpened = () => {
    afterOpening.current?.()
    afterOpening.current = null
  }
  const { picker, setPicker, open: openPicker } = useAttributePicker({ issue, project, canEdit, statusAbove, showPanel: showAttributes })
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
  const addLine = useAddLine()
  const [memory, remember] = useState<FoldMemory>({ open: false, kept: [] })
  // While the answer to Send back is written, its bar stays, whatever happens to the issue.
  const [asking, setAsking] = useState(false)
  // So does the comment box while it holds a comment that isn't saved.
  const [writing, setWriting] = useState(false)
  const onWriting = useCallback((on: boolean) => {
    setWriting(on)
    // Posted: Accept and Send back may take the place of the box that had the focus.
    if (!on && waiting && document.activeElement?.closest('[data-testid="comment-composer"]')) heading.current?.focus({ preventScroll: true })
  }, [waiting, heading])
  const attributes = { issue, project, canEdit, picker, setPicker, choose, error, parent, parentOptions, confirmed }
  const folds = { memory, remember }
  const bar = confirmed && canEdit
  const historyShown = v.open && confirmed
  const history = <HistoryPanel orgId={orgId} kind="issue" itemId={issue.id} v={v} />
  // The server gives the key: none until it has the issue.
  const key = issue.key ? [{ name: issue.key, shown: <span data-testid="issue-key">{issue.key}</span>, isKey: true }] : []
  // An agent finds what the server has.
  const line = issue.key && confirmed ? issueLine({ id: issue.id, key: issue.key, title: issue.title }) : undefined
  const checking = waiting && confirmed ? { workspaceId: project.workspaceId, issueId: issue.id } : undefined
  const toProject = (
    <Link className={styles.toProject} to="/o/$orgId/p/$projectKey" params={{ orgId, projectKey: project.keyPrefix }} search={steps.listSearch} onClick={(e) => !opensElsewhere(e) && steps.onLeave()}>
      {project.name}
    </Link>
  )
  const trash = useIssueTrash({ orgId, workspaceId: project.workspaceId, issue, subIssues: subs.length, descendants, admin: canAdmin, userId, onTrashed: steps.toList })
  const more = [
    ...(phone ? [{ label: 'Attributes', run: () => setAttributesOpen(true), testId: 'attributes-open' }, ...stepActions(steps, checking)] : []),
    ...(confirmed && canTrash ? [trash.action] : []),
  ]

  return (
    <article className={styles.view} data-fill-box="" data-testid="issue-view" data-open-issue={issue.id} aria-labelledby="issue-title">
      <ItemHeader
        onBack={steps.back}
        path={<ItemPath steps={phone ? key : [{ name: project.name, shown: toProject }, ...key]} testId="issue-keyline" />}
        copy={<CopyForAgent line={line} />}
        afterPath={<ItemName name={typed?.trim() || issue.title} title={heading} />}
        steps={!phone && <IssueSteps steps={steps} flash={flash} checking={checking} />}
        actionsRef={setActions}
        side={<PanelToggle side="right" shown={side.shown} moved={side.over && side.shown} onToggle={side.toggle} />}
      />
      {trash.confirm}
      {phone && attributesOpen && (
        <AttributeSheet {...attributes} folds={folds} statusAbove={statusAbove} onOpened={attributesOpened} onClose={() => setAttributesOpen(false)} returnFocus={() => edit.button.current?.focus()} />
      )}

      <ItemLayout
        testId="issue-layout"
        sideTestId="issue-side"
        sideShown={side.shown}
        over={side.over ? { onClose: side.close } : undefined}
        barBelow={bar}
        side={phone ? undefined : historyShown ? history : <aside className={styles.attributes} aria-label="Attributes"><AttributeSidebar {...attributes} folds={folds} /></aside>}
      >
        <div className={styles.main}>
          {statusAbove && <StatusAbove {...attributes} />}
          {phone && steps.status === 'failed' && <IssueNavigationStatus className={styles.stepsFailed} failed retry={steps.retry} />}
          <IssueHead orgId={orgId} issue={issue} editing={edit.editing} commitRef={commitTitle} headingRef={heading} onTyping={setTyped} subIssues={subs.length} line={waiting && <CheckLine issue={issue} status={waiting} server={server} />} />
          {phone && !attributesOpen && !(statusAbove && error?.field === 'status') && <ErrorNote error={error} />}
          {v.note && <RestoreNote note={v.note} onDismiss={v.dismissNote} />}
          <IssueDescription key={descriptionKey} orgId={orgId} issue={issue} v={controls} flushRef={flushDescription} confirmed={confirmed} edit={edit} actions={actions} more={more} canEdit={canEdit} checking={!!waiting}>
            {v.previewId && detail && <IssueVersionPreview orgId={orgId} issue={issue} project={project} server={server} description={detail.description} v={controls} />}
          </IssueDescription>
          {confirmed && <SubIssues orgId={orgId} issue={issue} project={project} subs={subs} trail={steps.trail} canEdit={canEdit} line={addLine.sub} />}
          {confirmed && issue.key && (
            <IssueLinks
              orgId={orgId}
              issue={{ id: issue.id, key: issue.key, title: issue.title, projectId: project.id, projectName: project.name, status: { id: status?.id ?? '', name: status?.name ?? '', category: status?.category ?? 'unstarted' } }}
              canEdit={canEdit}
              line={addLine.issue}
            />
          )}
          {confirmed && <LinkedPages orgId={orgId} issueId={issue.id} canEdit={canEdit} line={addLine.page} />}
          {confirmed && canEdit && <AddLine places={addLine} />}
          {confirmed && <Timeline orgId={orgId} issueId={issue.id} revision={issue.revision} />}
          {phone && historyShown && <div data-side-panel="">{history}</div>}
        </div>
      </ItemLayout>
      {bar && ((waiting && !writing) || asking
        ? <CheckBar orgId={orgId} issue={issue} project={project} pinned={!edit.editing} asking={asking} onAsking={setAsking} headingRef={heading} />
        : <CommentComposer orgId={orgId} issueId={issue.id} pinned={!edit.editing} onWriting={onWriting} />)}
    </article>
  )
}
