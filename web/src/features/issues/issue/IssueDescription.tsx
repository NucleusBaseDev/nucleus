import { useState, type ReactNode, type RefObject } from 'react'
import { createPortal } from 'react-dom'
import { emptyComment } from '../../../data/comments'
import { useIssues } from '../../../data/issuesHooks'
import { markdownToDoc } from '../../../data/paste'
import type { IssueRow } from '../../../data/issues'
import { NucleusEditor } from '../../../editor/Editor'
import type { LinkHeading } from '../../../editor/links'
import { issueLine } from '../../../ui/agentLine'
import { BrandedLoader } from '../../../ui/BrandedLoader'
import { copyForAgent } from '../../../ui/copyForAgent'
import type { MoreAction } from '../../../ui/MoreMenu'
import { choicesHeldBy, ChoicesPanel, ItemControls, ItemSaveStatus, type EditMode } from '../../edit'
import { useEditorFilesFor } from '../../files'
import type { Versioning } from '../../history'
import { useEditorLinksFor } from '../../links'
import { CheckDescription, CheckPanel } from '../check/CheckDescription'
import { KeptNotice, StaleNotice } from './DescriptionNotices'
import { saveState } from './saveState'
import { useDescriptionDraft } from './useDescriptionDraft'
import styles from './IssueDescription.module.css'

/**
 * The description in the editor, autosaved. Its save state and the item's
 * controls go into the header (`actions`), with `more` at the end of their "⋯"
 * menu. A version preview
 * (`children`) takes the editor's place. An empty description invites who may
 * edit it to add one (FEN-264). On an issue that waits for a person it is read
 * in the check screen's order (CheckDescription).
 */
export function IssueDescription({ orgId, issue, v, flushRef, confirmed, edit, actions, more, canEdit, checking, children }: {
  orgId: string
  issue: Pick<IssueRow, 'id' | 'key' | 'title'>
  v: Versioning
  flushRef: RefObject<() => void>
  confirmed: boolean
  edit: EditMode
  actions: HTMLElement | null
  more?: MoreAction[]
  canEdit: boolean
  /** The issue waits for a person: read with its Outcome and Acceptance criteria first. */
  checking: boolean
  children: ReactNode
}) {
  const issueId = issue.id
  const issues = useIssues()
  const links = useEditorLinksFor(orgId, issueId)
  const files = useEditorFilesFor(orgId, { kind: 'issue', id: issueId })
  const { detail, editorKey, dirty, stale, kept, reload, onChange, keepEdits } = useDescriptionDraft({ orgId, issueId, editing: edit.editing, flushRef })
  const [choices, setChoices] = useState<string | null>(null)
  // Edit that leaves the check screen's order opens an editor of its own, which takes the focus once.
  const [asked, setAsked] = useState({ request: edit.focusRequest, editorKey: -1 })
  if (asked.request !== edit.focusRequest) setAsked({ request: edit.focusRequest, editorKey: checking ? editorKey : -1 })
  if (!detail) return <BrandedLoader />
  const { state, text } = saveState(issues, issueId, dirty, v.saved)
  // An agent finds what the server has: not a heading whose save was refused.
  const copyHeading = confirmed && issue.key && !(stale && !stale.clean) && !issues.saveErrorOf(issueId) ? (h: LinkHeading) => void copyForAgent(issueLine({ id: issueId, key: issue.key!, title: issue.title }, h)) : undefined
  const empty = !edit.editing && !dirty && !stale && emptyComment(detail.description)
  // Edited or without a word, it is as written.
  const arranged = checking && !edit.editing && !empty
  const shared = { links, files, onCopyHeading: copyHeading, allowHTMLPreview: !v.previewId, tickable: canEdit && !stale && !v.restoring }
  return (
    <section className={styles.description} data-full-width="" aria-label="Description">
      {stale && <StaleNotice stale={stale} reload={reload} storageFailed={issues.storageFailed} onKeep={keepEdits} />}
      {!stale && kept && <KeptNotice version={kept} onOpenHistory={() => v.setOpen(true)} onDismiss={() => issues.dismissKept(issueId)} />}
      {actions &&
        createPortal(
          <>
            <ItemSaveStatus state={state} text={text} note={state === 'saved' && !!v.saved} />
            <ItemControls edit={edit} canEdit={canEdit} v={confirmed ? v : undefined} paused={!!stale} more={more} />
          </>,
          actions,
        )}
      {children}
      {!v.previewId && (
        <ChoicesPanel
          orgId={orgId}
          kind="issue"
          id={issueId}
          choices={choices}
          marks={issues.choices}
          canEdit={canEdit}
          unavailable={choicesHeldBy({ stale: !!stale, restoring: v.restoring, unsaved: !dirty && !!issues.saveErrorOf(issueId) })}
          flush={() => flushRef.current()}
        />
      )}
      {checking && empty && !v.previewId && <CheckPanel missing="This issue has no Outcome and no acceptance criteria." />}
      <div className={styles.editor} data-empty={empty || undefined} hidden={!!v.previewId}>
        {arranged ? (
          // A tick is saved at once: nothing waits here when the order changes back.
          <CheckDescription {...shared} onChoices={setChoices} version={editorKey} description={stale?.local ?? detail.description} onTick={(read) => { onChange(read); flushRef.current() }} />
        ) : (
          <NucleusEditor
            {...shared}
            key={`${issueId}:${editorKey}`}
            initial={stale?.local ?? detail.description}
            // Read, only a tick changes it, and that is saved at once: the order may change before a timer ends.
            onChange={(read) => { onChange(read); if (!edit.editing) flushRef.current() }}
            label="Issue description"
            pasteMarkdown={markdownToDoc}
            onChoices={setChoices}
            live
            readOnly={!edit.editing || v.restoring}
            focusRequest={edit.focusRequest}
            focusOnStart={asked.editorKey === editorKey}
            onExit={edit.leave}
          />
        )}
        {empty && canEdit && (
          <button type="button" className={styles.invite} onClick={edit.enter} data-testid="add-description">
            Add a description
          </button>
        )}
      </div>
    </section>
  )
}
