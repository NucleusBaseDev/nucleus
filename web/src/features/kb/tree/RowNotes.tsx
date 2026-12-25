import type { ReactNode } from 'react'
import { useKb } from '../../../data/kbHooks'
import { storedOf, type Row } from './visibleRows'
import rowNote from '../../../ui/rowNote.module.css'
import button from '../../../ui/button.module.css'
import styles from './RowNotes.module.css'

/** Under a row: a create or a change that couldn't be saved, or why the last change was refused. */
export function RowNotes({ row: r, error, errorId, clearError }: { row: Row; error: string | undefined; errorId: string; clearError: () => void }) {
  const kb = useKb()
  const { failed, commandId } = storedOf(r)
  return (
    <>
      {failed && commandId && (
        <FailedNote onRetry={() => (clearError(), kb.retry(commandId))} onDiscard={() => (clearError(), kb.discard(commandId))}>
          Couldn’t save {r.name}.
        </FailedNote>
      )}
      {!failed && kb.failedFor(r.id) && !kb.failedFor(r.id)!.create && (
        <FailedNote onRetry={() => kb.retry(kb.failedFor(r.id)!.commandId)} onDiscard={() => kb.discard(kb.failedFor(r.id)!.commandId)}>
          Couldn’t save changes to {r.name}.
        </FailedNote>
      )}
      {error && !failed && (
        <p className={`${rowNote.note} ${rowNote.error} ${styles.treeNote}`} id={errorId} data-testid="tree-error">
          {error}
        </p>
      )}
    </>
  )
}

function FailedNote({ children, onRetry, onDiscard }: { children: ReactNode; onRetry: () => void; onDiscard: () => void }) {
  return (
    <div className={`${rowNote.note} ${rowNote.error} ${styles.treeNote}`}>
      <span>{children}</span>
      <button type="button" className={button.quietButton} onClick={onRetry}>
        Retry
      </button>
      <button type="button" className={button.quietButton} onClick={onDiscard}>
        Discard
      </button>
    </div>
  )
}
