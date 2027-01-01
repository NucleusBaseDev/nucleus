import { Button } from './Button'
import styles from './RestoreNote.module.css'

/** A restore's outcome, or why it failed (with Try again when it may work). */
export type RestoreOutcome = { text: string; retry?: () => void }

/** The outcome of a restore: what was restored and any field kept as it was. */
export function RestoreNote({ note, onDismiss }: { note: RestoreOutcome; onDismiss: () => void }) {
  return (
    <p className={styles.restoreNote} data-testid="restore-note">
      {note.text}{' '}
      {note.retry && (
        <Button kind="quiet" size="small" onClick={note.retry}>
          Try again
        </Button>
      )}
      <Button kind="quiet" size="small" onClick={onDismiss}>
        Dismiss
      </Button>
    </p>
  )
}
