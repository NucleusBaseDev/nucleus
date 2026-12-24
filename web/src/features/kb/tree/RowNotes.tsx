import type { ReactNode } from 'react'
import { useKb } from '../../../data/kbHooks'
import { storedOf, type Row } from './visibleRows'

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
        <p className="tree-note tree-error" id={errorId} data-testid="tree-error">
          {error}
        </p>
      )}
    </>
  )
}

function FailedNote({ children, onRetry, onDiscard }: { children: ReactNode; onRetry: () => void; onDiscard: () => void }) {
  return (
    <div className="tree-note tree-failed">
      <span>{children}</span>
      <button type="button" className="tree-note-btn" onClick={onRetry}>
        Retry
      </button>
      <button type="button" className="tree-note-btn" onClick={onDiscard}>
        Discard
      </button>
    </div>
  )
}
