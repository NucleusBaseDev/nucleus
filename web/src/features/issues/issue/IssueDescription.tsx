import type { ReactNode, RefObject } from 'react'
import { createPortal } from 'react-dom'
import { useIssues } from '../../../data/issuesHooks'
import { markdownToDoc } from '../../../data/paste'
import { NucleusEditor } from '../../../editor/Editor'
import { BrandedLoader } from '../../../ui/BrandedLoader'
import { EditButton, type EditMode } from '../../edit'
import { useEditorFilesFor } from '../../files'
import { VersionControls, type Versioning } from '../../history'
import { useEditorLinksFor } from '../../links'
import { KeptNotice, StaleNotice } from './DescriptionNotices'
import { saveState } from './saveState'
import { useDescriptionDraft } from './useDescriptionDraft'
import styles from './IssueDescription.module.css'
import status from '../../../ui/saveStatus.module.css'

/**
 * The description in the editor, autosaved. Its save state, the Edit button
 * and the version controls go into the item bar (`actions`). A version preview
 * (`children`) takes the editor's place.
 */
export function IssueDescription({ orgId, issueId, v, flushRef, confirmed, edit, actions, canEdit, children }: {
  orgId: string
  issueId: string
  v: Versioning
  flushRef: RefObject<() => void>
  confirmed: boolean
  edit: EditMode
  actions: HTMLElement | null
  canEdit: boolean
  children: ReactNode
}) {
  const issues = useIssues()
  const links = useEditorLinksFor(orgId)
  const files = useEditorFilesFor(orgId, { kind: 'issue', id: issueId })
  const { detail, editorKey, dirty, stale, kept, reload, onChange, keepEdits } = useDescriptionDraft({ orgId, issueId, editing: edit.editing, flushRef })
  if (!detail) return <BrandedLoader />
  const { state, text } = saveState(issues, issueId, dirty, v.saved)
  return (
    <section className={styles.description} data-full-width="" aria-label="Description">
      {stale && <StaleNotice stale={stale} reload={reload} storageFailed={issues.storageFailed} onKeep={keepEdits} />}
      {!stale && kept && <KeptNotice version={kept} onOpenHistory={() => v.setOpen(true)} onDismiss={() => issues.dismissKept(issueId)} />}
      {actions &&
        createPortal(
          <>
            <p className={status.saveStatus} data-state={state} data-testid="save-status">
              <i aria-hidden="true" />
              {text}
            </p>
            {canEdit && <EditButton edit={edit} />}
            {confirmed && <VersionControls v={v} disabled={!!stale} />}
          </>,
          actions,
        )}
      {children}
      <div className={styles.editor} hidden={!!v.previewId}>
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
      </div>
    </section>
  )
}
