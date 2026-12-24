/** A restore's outcome, or why it failed (with Try again when it may work). */
export type RestoreOutcome = { text: string; retry?: () => void }

/** The outcome of a restore: what was restored and any field kept as it was. */
export function RestoreNote({ note, onDismiss }: { note: RestoreOutcome; onDismiss: () => void }) {
  return (
    <p className="restore-note" data-testid="restore-note">
      {note.text}{' '}
      {note.retry && (
        <button type="button" className="tree-note-btn" onClick={note.retry}>
          Try again
        </button>
      )}
      <button type="button" className="tree-note-btn" onClick={onDismiss}>
        Dismiss
      </button>
    </p>
  )
}
