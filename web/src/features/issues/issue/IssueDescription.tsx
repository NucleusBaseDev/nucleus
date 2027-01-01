import type { ReactNode, RefObject } from 'react'
import { createPortal } from 'react-dom'
import { emptyComment } from '../../../data/comments'
import { useIssues } from '../../../data/issuesHooks'
import { markdownToDoc } from '../../../data/paste'
import { NucleusEditor } from '../../../editor/Editor'
import { BrandedLoader } from '../../../ui/BrandedLoader'
import type { MoreAction } from '../../../ui/MoreMenu'
import { ItemControls, ItemSaveStatus, type EditMode } from '../../edit'
import { useEditorFilesFor } from '../../files'
import type { Versioning } from '../../history'
import { useEditorLinksFor } from '../../links'
import { KeptNotice, StaleNotice } from './DescriptionNotices'
import { saveState } from './saveState'
import { useDescriptionDraft } from './useDescriptionDraft'
import styles from './IssueDescription.module.css'

/**
 * The description in the editor, autosaved. Its save state and the item's
 * controls go into the header (`actions`), with `more` at the end of their "⋯"
 * menu. A version preview
 * (`children`) takes the editor's place. An empty description invites who may
 * edit it to add one (FEN-264).
 */
export function IssueDescription({ orgId, issueId, v, flushRef, confirmed, edit, actions, more, canEdit, children }: {
  orgId: string
  issueId: string
  v: Versioning
  flushRef: RefObject<() => void>
  confirmed: boolean
  edit: EditMode
  actions: HTMLElement | null
  more?: MoreAction[]
  canEdit: boolean
  children: ReactNode
}) {
  const issues = useIssues()
  const links = useEditorLinksFor(orgId, issueId)
  const files = useEditorFilesFor(orgId, { kind: 'issue', id: issueId })
  const { detail, editorKey, dirty, stale, kept, reload, onChange, keepEdits } = useDescriptionDraft({ orgId, issueId, editing: edit.editing, flushRef })
  if (!detail) return <BrandedLoader />
  const { state, text } = saveState(issues, issueId, dirty, v.saved)
  const empty = !edit.editing && !dirty && !stale && emptyComment(detail.description)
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
      <div className={styles.editor} data-empty={empty || undefined} hidden={!!v.previewId}>
        <NucleusEditor
          key={`${issueId}:${editorKey}`}
          initial={detail.description}
          onChange={onChange}
          label="Issue description"
          links={links}
          files={files}
          pasteMarkdown={markdownToDoc}
          live
          allowHTMLPreview={!v.previewId}
          readOnly={!edit.editing || v.restoring}
          tickable={canEdit && !stale && !v.restoring}
          focusRequest={edit.focusRequest}
          onExit={edit.leave}
        />
        {empty && canEdit && (
          <button type="button" className={styles.invite} onClick={edit.enter} data-testid="add-description">
            Add a description
          </button>
        )}
      </div>
    </section>
  )
}
