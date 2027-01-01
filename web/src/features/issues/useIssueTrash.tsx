import { Dialog } from 'radix-ui'
import { useId, useState } from 'react'
import { ApiError } from '../../data/client'
import { issuesErrorCopy, type IssueRow } from '../../data/issues'
import { useIssues } from '../../data/issuesHooks'
import { useKb } from '../../data/kbHooks'
import { Button, IconButton } from '../../ui/Button'
import { announce } from '../../ui/announce'
import { RadioGroup } from '../../ui/CheckBox'
import { CloseIcon } from '../../ui/icons'
import { classes } from '../../ui/classes'
import type { MoreAction } from '../../ui/MoreMenu'
import dialog from '../../ui/dialog.module.css'
import field from '../../ui/field.module.css'
import hint from '../../ui/hint.module.css'
import { useOfferUndo } from '../undo'
import { trashed } from './undoOffer'
import styles from './useIssueTrash.module.css'

const TRASH_TOO = { value: 'trash', label: 'Move them to the trash too', testId: 'sub-issues-trash' } as const
const KEEP = { value: 'detach', label: 'Keep them as top-level issues', testId: 'sub-issues-detach' } as const

/**
 * Move to trash (AD-28) for the issue's "⋯" menu, and the dialog it opens, for
 * an Admin or the Editor who created the issue: the caller decides. An issue with
 * sub-issues asks what happens to them: they go too, or stay as top-level
 * issues. "They go too" is offered to an Admin, or to someone who created
 * the issue and every one of them;
 * without the whole set at hand the choice starts at "keep". A refusal shows
 * its reason in the dialog, and a refusal for sub-issues asks the question.
 * Afterwards the message offers Undo, in the view that `onTrashed` opens.
 */
export function useIssueTrash({ orgId, workspaceId, issue, subIssues, descendants, admin, userId, onTrashed }: {
  orgId: string
  workspaceId: string
  issue: IssueRow
  /** How many direct sub-issues the issue has, as the server and this tab know. */
  subIssues: number
  /** The issue's live sub-issues at every depth, or null when the project list isn't fully loaded. */
  descendants: IssueRow[] | null
  admin: boolean
  userId: string | undefined
  onTrashed: () => void
}) {
  const issues = useIssues()
  const { undo } = useKb()
  const offerUndo = useOfferUndo()
  const [open, setOpen] = useState(false)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  // Set when the server refused for sub-issues this view didn't know about.
  const [asked, setAsked] = useState(false)
  const direct = subIssues
  const hasSubs = direct > 0 || asked
  const known = descendants !== null
  const mayTrashAll = admin || (known && !!userId && issue.createdBy === userId && descendants.every((d) => d.createdBy === userId))
  const [choice, setChoice] = useState<'trash' | 'detach'>('detach')
  const id = useId()
  const errorId = `${id}-error`
  const helpId = `${id}-help`
  const openDialog = () => {
    setError('')
    // The default is decided as the dialog opens: "trash" only with the whole set known and allowed.
    setChoice(mayTrashAll && known ? 'trash' : 'detach')
    setOpen(true)
  }

  const go = async () => {
    if (busy) return
    setBusy(true)
    setError('')
    try {
      const res = await issues.trashIssue(orgId, issue.id, hasSubs ? (mayTrashAll ? choice : 'detach') : undefined)
      setOpen(false)
      offerUndo(undo.ofTrash(orgId, issue, workspaceId, res), trashed(issue, res.items.length - 1))
      onTrashed()
    } catch (err) {
      if (err instanceof ApiError && err.code === 'validation' && err.details?.reason === 'sub_issues' && !hasSubs) {
        // Sub-issues this view didn't know about: ask what happens to them.
        setAsked(true)
        setChoice('detach')
        const text = 'It has sub-issues. Choose what happens to them.'
        setError(text)
        announce(text, 'assertive')
        return
      }
      const text = err instanceof ApiError ? issuesErrorCopy(err) : 'Couldn’t move it to the trash. Try again.'
      setError(text)
      announce(text, 'assertive')
    } finally {
      setBusy(false)
    }
  }

  const action: MoreAction = { label: 'Move to trash…', run: openDialog, testId: 'issue-trash' }
  const confirm = (
    <Dialog.Root open={open} onOpenChange={(o) => !busy && setOpen(o)}>
      <Dialog.Portal>
        <Dialog.Overlay className={dialog.scrim} />
        <Dialog.Content className={dialog.dialogBox} data-testid="issue-trash-dialog">
          <div className={dialog.dialogHead}>
            <Dialog.Title className={dialog.dialogTitle}>Move {issue.key} to the trash?</Dialog.Title>
            <Dialog.Close asChild>
              <IconButton aria-label="Close">
                <CloseIcon size={16} />
              </IconButton>
            </Dialog.Close>
          </div>
          <Dialog.Description className={dialog.dialogText}>
            {direct > 0
              ? `${issue.title} has ${direct} sub-issue${direct === 1 ? '' : 's'}${known && descendants.length > direct ? ` (${descendants.length} with theirs)` : ''}. What happens to them?`
              : hasSubs
                ? `${issue.title} has sub-issues. What happens to them?`
                : `${issue.title} moves to the trash.`}
          </Dialog.Description>
          {hasSubs && (
            <div className={styles.choice}>
              <RadioGroup
                label="Sub-issues"
                hideLabel
                options={[...(mayTrashAll ? [TRASH_TOO] : []), KEEP]}
                value={choice}
                onChange={setChoice}
                busy={busy}
                aria-describedby={classes(!mayTrashAll && helpId, !!error && errorId) || undefined}
              />
              {!mayTrashAll && (
                <p className={hint.helpText} id={helpId}>
                  {known
                    ? 'Someone else created this issue or some of its sub-issues, so only an admin can move them to the trash with it.'
                    : 'Only an admin can move them to the trash with it from here.'}
                </p>
              )}
            </div>
          )}
          {error && (
            <p className={field.fieldError} id={errorId} role="alert" data-testid="issue-trash-error">
              {error}
            </p>
          )}
          <div className={dialog.dialogActions}>
            <Dialog.Close asChild>
              <Button>
                Cancel
              </Button>
            </Dialog.Close>
            <Button kind="delete" busy={busy} busyLabel="Moving…" onClick={() => void go()} data-testid="issue-trash-confirm">
              Move to trash
            </Button>
          </div>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  )
  return { action, confirm }
}
