import { Dialog, DropdownMenu } from 'radix-ui'
import { useId, useRef, useState } from 'react'
import { ApiError } from '../../data/client'
import { issuesErrorCopy, type IssueRow } from '../../data/issues'
import { useIssues } from '../../data/issuesHooks'
import { keepMovedFocus } from '../../ui/focus'
import { announce } from '../../ui/announce'
import { CloseIcon, MoreIcon } from '../../ui/icons'
import button from '../../ui/button.module.css'
import dialog from '../../ui/dialog.module.css'
import field from '../../ui/field.module.css'
import hint from '../../ui/hint.module.css'
import srOnly from '../../ui/srOnly.module.css'
import styles from './IssueTrash.module.css'
import bar from '../../ui/barButton.module.css'
import menu from '../../ui/menu.module.css'

/**
 * The issue's "⋯" menu with Move to trash (AD-28), for an Admin or
 * the Editor who created the issue: the caller decides. An issue with
 * sub-issues asks what happens to them: they go too, or stay as top-level
 * issues. "They go too" is offered to an Admin, or to someone who created
 * the issue and every one of them;
 * without the whole set at hand the choice starts at "keep". A refusal shows
 * its reason in the dialog, and a refusal for sub-issues asks the question.
 */
export function IssueTrash({ orgId, issue, subIssues, descendants, admin, userId, onTrashed }: {
  orgId: string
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
  const [open, setOpen] = useState(false)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const after = useRef<(() => void) | null>(null)
  // Set when the server refused for sub-issues this view didn't know about.
  const [asked, setAsked] = useState(false)
  const direct = subIssues
  const hasSubs = direct > 0 || asked
  const known = descendants !== null
  const mayTrashAll = admin || (known && !!userId && issue.createdBy === userId && descendants.every((d) => d.createdBy === userId))
  const [choice, setChoice] = useState<'trash' | 'detach'>('detach')
  const name = useId()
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
      const n = res.items.length - 1
      announce(n > 0 ? `Moved ${issue.key} and ${n} sub-issue${n === 1 ? '' : 's'} to the trash` : `Moved ${issue.key} to the trash`)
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

  return (
    <>
      <DropdownMenu.Root>
        <DropdownMenu.Trigger className={`${bar.barButton} ${styles.more}`} aria-label="More actions" data-testid="issue-more">
          <MoreIcon size={15} />
        </DropdownMenu.Trigger>
        <DropdownMenu.Portal>
          <DropdownMenu.Content
            className={menu.popup}
            align="end"
            sideOffset={4}
            onCloseAutoFocus={(e) => {
              const fn = after.current
              after.current = null
              // A chosen dialog takes focus when it opens.
              if (!fn) return keepMovedFocus(e)
              e.preventDefault()
              fn()
            }}
          >
            <DropdownMenu.Item className={menu.menuItem} onSelect={() => (after.current = openDialog)} data-testid="issue-trash">
              Move to trash…
            </DropdownMenu.Item>
          </DropdownMenu.Content>
        </DropdownMenu.Portal>
      </DropdownMenu.Root>
      <Dialog.Root open={open} onOpenChange={(o) => !busy && setOpen(o)}>
        <Dialog.Portal>
          <Dialog.Overlay className={dialog.scrim} />
          <Dialog.Content className={dialog.dialogBox} data-testid="issue-trash-dialog">
            <div className={dialog.dialogHead}>
              <Dialog.Title className={dialog.dialogTitle}>Move {issue.key} to the trash?</Dialog.Title>
              <Dialog.Close className={button.iconButton} aria-label="Close">
                <CloseIcon size={16} />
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
              <fieldset className={styles.choice}>
                <legend className={srOnly.srOnly}>Sub-issues</legend>
                {mayTrashAll && (
                  <label className={styles.option}>
                    <input type="radio" name={name} value="trash" checked={choice === 'trash'} onChange={() => setChoice('trash')} data-testid="sub-issues-trash" />
                    Move them to the trash too
                  </label>
                )}
                <label className={styles.option}>
                  <input type="radio" name={name} value="detach" checked={choice === 'detach'} onChange={() => setChoice('detach')} data-testid="sub-issues-detach" />
                  Keep them as top-level issues
                </label>
                {!mayTrashAll && (
                  <p className={hint.helpText}>
                    {known
                      ? 'Someone else created this issue or some of its sub-issues, so only an admin can move them to the trash with it.'
                      : 'Only an admin can move them to the trash with it from here.'}
                  </p>
                )}
              </fieldset>
            )}
            {error && (
              <p className={field.fieldError} role="alert" data-testid="issue-trash-error">
                {error}
              </p>
            )}
            <div className={dialog.dialogActions}>
              <Dialog.Close className={button.ghostButton} type="button">
                Cancel
              </Dialog.Close>
              <button type="button" className={button.dangerButton} aria-disabled={busy || undefined} onClick={() => void go()} data-testid="issue-trash-confirm">
                Move to trash
              </button>
            </div>
          </Dialog.Content>
        </Dialog.Portal>
      </Dialog.Root>
    </>
  )
}
