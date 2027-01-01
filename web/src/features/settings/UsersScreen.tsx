import { useQueryClient } from '@tanstack/react-query'
import { Dialog } from 'radix-ui'
import { useId, useRef, useState, type FormEvent } from 'react'
import { accountErrorCopy, createUser, passwordErrorCopy, resetPassword, setOrgCreator, setUserActive, useUsers } from '../../data/access'
import { ApiError, newId, type UserJSON } from '../../data/client'
import { useSession } from '../../data/queries'
import { Button, IconButton } from '../../ui/Button'
import { CheckBox } from '../../ui/CheckBox'
import { DateText } from '../../ui/DateText'
import { announce } from '../../ui/announce'
import { useHeadingFocus } from '../../ui/focus'
import { CloseIcon, PlusIcon } from '../../ui/icons'
import { useScreenTitle } from '../../ui/screenTitle'
import { DeactivateDialog } from './DeactivateDialog'
import settingsScreen from './settingsScreen.module.css'
import accountList from './accountList.module.css'
import dialog from '../../ui/dialog.module.css'
import field from '../../ui/field.module.css'
import hint from '../../ui/hint.module.css'
import styles from './UsersScreen.module.css'

/**
 * Instance settings › Users (EXPERIENCE Instance settings › Users, FR-8):
 * root sees every account; another admin sees the people who hold a role
 * somewhere they administer and the accounts they created (owner decision
 * 2026-12-04), newest last. Root and admins add a user with a username
 * and an initial password, which they hand over themselves. Root's own row
 * shows only to root, as "root · You", with no actions. Reset password
 * shows where the server would accept it (FR-9): root on anyone else; an
 * admin on people whose every role lies where they administer. Root grants
 * and revokes "Can create organizations" per user (FR-11); everyone who
 * sees the list sees who holds it. Deactivate shows where Reset password does,
 * and asks first; a deactivated person's row offers Activate in its place.
 */
export function UsersScreen() {
  const heading = useRef<HTMLHeadingElement>(null)
  const addButton = useRef<HTMLButtonElement>(null)
  useHeadingFocus(heading)
  useScreenTitle('Users')
  const users = useUsers()
  const root = !!useSession().data?.user?.root
  const qc = useQueryClient()
  const [adding, setAdding] = useState(false)
  const [resetting, setResetting] = useState<UserJSON | null>(null)
  const [notice, setNotice] = useState('')
  const [toggling, setToggling] = useState<string | null>(null)
  const [refusal, setRefusal] = useState<{ id: string; text: string } | null>(null)
  const [deactivating, setDeactivating] = useState<UserJSON | null>(null)
  const [activating, setActivating] = useState<string | null>(null)
  const resetButtons = useRef(new Map<string, HTMLButtonElement>())
  const activeButtons = useRef(new Map<string, HTMLButtonElement>())
  const refused = users.error instanceof ApiError && users.error.code === 'forbidden'

  const activate = async (u: UserJSON) => {
    if (activating) return
    setActivating(u.id)
    setNotice('')
    try {
      await setUserActive(qc, u.id, true)
      const text = `${u.username} is active again. They sign in with their password and make new access tokens.`
      announce(text)
      setNotice(text)
    } catch (err) {
      const text = `${u.username} wasn’t activated. ${accountErrorCopy(err)}`
      announce(text, 'assertive')
      setNotice(text)
    } finally {
      setActivating(null)
    }
  }

  return (
    <section className={settingsScreen.settingsScreen} aria-labelledby="users-title" data-testid="users-screen">
      <div className={styles.usersHead}>
        <h1 className={settingsScreen.screenTitle} id="users-title" ref={heading} tabIndex={-1}>
          Users
        </h1>
        {!refused && (
          <Button ref={addButton} kind="main" onClick={() => setAdding(true)} data-testid="add-user">
            <PlusIcon size={14} /> Add user
          </Button>
        )}
      </div>
      <p className={settingsScreen.screenLead}>
        {root
          ? 'People who can sign in to this Nucleus.'
          : 'People with a role in what you administer, and the people you added.'}{' '}
        A new user sees nothing until someone gives them a role in Members.
      </p>
      {notice && (
        <p className={styles.usersNotice} role="status" data-testid="users-notice">
          {notice}
        </p>
      )}
      {users.isPending ? (
        <p className={hint.quietNote}>Loading…</p>
      ) : refused ? (
        <p className={hint.quietNote}>Only root and admins manage users.</p>
      ) : users.isError ? (
        <p className={hint.quietNote}>
          Couldn’t load users.{' '}
          <Button kind="quiet" size="small" onClick={() => void users.refetch()}>
            Retry
          </Button>
        </p>
      ) : (
        <ul className={accountList.accountList} data-testid="user-list">
          {users.data.map((u) => (
            <li key={u.id} className={`${accountList.accountRow} ${styles.userRow}`} data-testid="user-row" data-deactivated={u.deactivated || undefined}>
              <div className={accountList.accountText}>
                <p className={accountList.accountHead}>
                  <span className={accountList.accountName}>{u.username}</span>
                  {(u.root || u.you) && (
                    <span className={hint.metaHint}>
                      {[u.root && 'root', u.you && 'You'].filter(Boolean).join(' · ')}
                    </span>
                  )}
                </p>
                <p className={accountList.accountMeta}>
                  <span>Added <DateText at={u.createdAt} afterWord /></span>
                  {u.noAccess && <span data-testid="user-no-access">No access yet</span>}
                  {u.deactivated && <span>Deactivated</span>}
                  {!u.root && u.createsOrgs && !root && <span data-testid="user-creates-orgs">Can create organizations</span>}
                </p>
              </div>
              {!u.root && !u.you && (root || u.canManage) && (
                <div className={styles.userActions}>
                  {root && (
                    <div className={styles.creator}>
                      <CheckBox
                        checked={!!u.createsOrgs}
                        busy={toggling === u.id}
                        invalid={refusal?.id === u.id}
                        aria-describedby={refusal?.id === u.id ? `creator-error-${u.id}` : undefined}
                        onChange={(allowed) => {
                          setToggling(u.id)
                          setRefusal(null)
                          setOrgCreator(qc, u.id, allowed)
                            .then(() => announce(allowed ? `${u.username} can create organizations` : `${u.username} can no longer create organizations`))
                            .catch((err: unknown) => setRefusal({ id: u.id, text: accountErrorCopy(err) }))
                            .finally(() => setToggling(null))
                        }}
                        data-testid="user-creator-toggle"
                      >
                        Can create organizations
                      </CheckBox>
                      {refusal?.id === u.id && <p className={field.fieldError} id={`creator-error-${u.id}`} role="alert">{refusal.text}</p>}
                    </div>
                  )}
                  {u.canManage && (
                    <Button
                      size="small"
                      aria-label={`Reset password for ${u.username}`}
                      ref={(el) => {
                        if (el) resetButtons.current.set(u.id, el)
                        else resetButtons.current.delete(u.id)
                      }}
                      onClick={() => {
                        setNotice('')
                        setResetting(u)
                      }}
                      data-testid="reset-password"
                    >
                      Reset password
                    </Button>
                  )}
                  {u.canManage && (
                    <Button
                      kind={u.deactivated ? 'normal' : 'delete'}
                      size="small"
                      busy={activating === u.id}
                      busyLabel={u.deactivated ? 'Activating…' : undefined}
                      aria-label={`${u.deactivated ? 'Activate' : 'Deactivate'} ${u.username}`}
                      ref={(el) => {
                        if (el) activeButtons.current.set(u.id, el)
                        else activeButtons.current.delete(u.id)
                      }}
                      onClick={() => {
                        if (u.deactivated) return void activate(u)
                        setNotice('')
                        setDeactivating(u)
                      }}
                      data-testid="user-active"
                    >
                      {u.deactivated ? 'Activate' : 'Deactivate'}
                    </Button>
                  )}
                </div>
              )}
            </li>
          ))}
        </ul>
      )}
      {resetting && (
        <ResetPasswordDialog
          user={resetting}
          onClose={(done) => {
            setResetting(null)
            if (done) setNotice(done)
          }}
          returnFocus={() => resetButtons.current.get(resetting.id)?.focus()}
        />
      )}
      {deactivating && (
        <DeactivateDialog
          user={deactivating}
          onClose={(done) => {
            setDeactivating(null)
            if (done) setNotice(done)
          }}
          returnFocus={() => activeButtons.current.get(deactivating.id)?.focus()}
        />
      )}
      {adding && (
        <AddUserDialog
          onClose={() => {
            setAdding(false)
            addButton.current?.focus()
          }}
        />
      )}
    </section>
  )
}

function AddUserDialog({ onClose }: { onClose: () => void }) {
  const qc = useQueryClient()
  const id = useId()
  const nameInput = useRef<HTMLInputElement>(null)
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState<{ field: 'username' | 'password' | 'form'; text: string } | null>(null)
  const [busy, setBusy] = useState(false)
  // Reused while the outcome of a create is unknown, so a retry never makes two users.
  const userId = useRef<string | null>(null)

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    if (busy) return
    if (!username.trim()) return setError({ field: 'username', text: 'Enter a username.' })
    if ([...password].length < 12) return setError({ field: 'password', text: 'Passwords need at least 12 characters.' })
    setBusy(true)
    setError(null)
    const using = (userId.current ??= newId())
    try {
      const u = await createUser(qc, username.trim(), password, using)
      announce(`Added ${u.username}`)
      onClose()
    } catch (err) {
      const unknown = !(err instanceof ApiError) || err.code === 'unavailable'
      if (!unknown) userId.current = null
      const reason = err instanceof ApiError ? err.details?.reason : undefined
      const part = typeof reason === 'string' && reason.startsWith('password') ? 'password' : typeof reason === 'string' && reason.startsWith('username') ? 'username' : 'form'
      // EXPERIENCE: "Username taken" shows inline; the dialog stays open.
      setError({ field: part, text: reason === 'username_taken' ? 'Username taken' : accountErrorCopy(err) })
      announce(accountErrorCopy(err), 'assertive')
      if (part === 'username') nameInput.current?.focus()
    } finally {
      setBusy(false)
    }
  }

  const errorFor = (part: 'username' | 'password' | 'form') =>
    error?.field === part ? (
      <p className={field.fieldError} id={`${id}-${part}-error`} data-testid={`${part}-error`}>
        {error.text}
      </p>
    ) : null

  return (
    <Dialog.Root open onOpenChange={(o) => !o && onClose()}>
      <Dialog.Portal>
        <Dialog.Overlay className={dialog.scrim} />
        <Dialog.Content
          className={dialog.dialogBox}
          aria-describedby={`${id}-help`}
          data-testid="add-user-dialog"
          onOpenAutoFocus={(e) => {
            e.preventDefault()
            nameInput.current?.focus()
          }}
        >
          <div className={dialog.dialogHead}>
            <Dialog.Title className={dialog.dialogTitle}>Add user</Dialog.Title>
            <Dialog.Close asChild>
              <IconButton aria-label="Close">
                <CloseIcon size={16} />
              </IconButton>
            </Dialog.Close>
          </div>
          <p className={dialog.dialogText} id={`${id}-help`}>
            Give them the username and password yourself. They see nothing until you give them a role.
          </p>
          <form className={styles.accountForm} onSubmit={(e) => void submit(e)} noValidate>
            <label className={field.fieldLabel} htmlFor={`${id}-name`}>
              Username
            </label>
            <input
              ref={nameInput}
              id={`${id}-name`}
              className={field.fieldInput}
              value={username}
              maxLength={80}
              autoComplete="off"
              autoCapitalize="none"
              spellCheck={false}
              readOnly={busy}
              aria-invalid={error?.field === 'username' || undefined}
              aria-describedby={error?.field === 'username' ? `${id}-username-error` : undefined}
              onChange={(e) => {
                setUsername(e.target.value)
                setError(null)
                userId.current = null
              }}
              data-testid="new-username"
            />
            {errorFor('username')}
            <label className={field.fieldLabel} htmlFor={`${id}-password`}>
              Initial password
            </label>
            <input
              id={`${id}-password`}
              className={field.fieldInput}
              type="password"
              value={password}
              autoComplete="new-password"
              readOnly={busy}
              aria-invalid={error?.field === 'password' || undefined}
              aria-describedby={error?.field === 'password' ? `${id}-password-error` : `${id}-password-help`}
              onChange={(e) => {
                setPassword(e.target.value)
                setError(null)
                // A changed form is a new request: a retry must not return the old account.
                userId.current = null
              }}
              data-testid="new-password"
            />
            {errorFor('password') ?? (
              <p className={field.fieldHelp} id={`${id}-password-help`}>
                At least 12 characters.
              </p>
            )}
            {errorFor('form')}
            <div className={dialog.dialogActions}>
              <Dialog.Close asChild>
                <Button>
                  Cancel
                </Button>
              </Dialog.Close>
              <Button type="submit" kind="main" busy={busy} busyLabel="Adding…" data-testid="confirm-add-user">
                Add user
              </Button>
            </div>
          </form>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  )
}

/**
 * Reset password confirms before acting (EXPERIENCE Instance settings ›
 * Users): the new password twice, and what happens to the user's sessions.
 * The admin hands the new password over themselves.
 */
function ResetPasswordDialog({ user, onClose, returnFocus }: { user: UserJSON; onClose: (done?: string) => void; returnFocus: () => void }) {
  const id = useId()
  const first = useRef<HTMLInputElement>(null)
  const confirmRef = useRef<HTMLInputElement>(null)
  const [password, setPassword] = useState('')
  const [confirm, setConfirm] = useState('')
  const [error, setError] = useState<{ field: 'password' | 'confirm' | 'form'; text: string } | null>(null)
  const [busy, setBusy] = useState(false)

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    if (busy) return
    if ([...password].length < 12) return setError({ field: 'password', text: 'Passwords need at least 12 characters.' })
    if (password !== confirm) {
      setError({ field: 'confirm', text: 'The passwords don’t match.' })
      confirmRef.current?.focus()
      return
    }
    setBusy(true)
    setError(null)
    try {
      const r = await resetPassword(user.id, password)
      const ended = r.sessionsEnded === 0 ? 'They had no open sessions.' : r.sessionsEnded === 1 ? 'Their session was signed out.' : `Their ${r.sessionsEnded} sessions were signed out.`
      const text = `Password reset for ${user.username}. ${ended}`
      announce(text)
      onClose(text)
    } catch (err) {
      const reason = err instanceof ApiError ? err.details?.reason : undefined
      setError({ field: typeof reason === 'string' && reason.startsWith('password') ? 'password' : 'form', text: passwordErrorCopy(err) })
      announce(passwordErrorCopy(err), 'assertive')
    } finally {
      setBusy(false)
    }
  }

  const errorFor = (part: 'password' | 'confirm' | 'form') =>
    error?.field === part ? (
      <p className={field.fieldError} id={`${id}-${part}-error`} data-testid={`reset-${part}-error`}>
        {error.text}
      </p>
    ) : null

  return (
    <Dialog.Root open onOpenChange={(o) => !o && onClose()}>
      <Dialog.Portal>
        <Dialog.Overlay className={dialog.scrim} />
        <Dialog.Content
          className={dialog.dialogBox}
          aria-describedby={`${id}-help`}
          data-testid="reset-password-dialog"
          onOpenAutoFocus={(e) => {
            e.preventDefault()
            first.current?.focus()
          }}
          onCloseAutoFocus={(e) => {
            // Back to the row's Reset password button.
            e.preventDefault()
            returnFocus()
          }}
        >
          <div className={dialog.dialogHead}>
            <Dialog.Title className={dialog.dialogTitle}>Reset password for {user.username}?</Dialog.Title>
            <Dialog.Close asChild>
              <IconButton aria-label="Close">
                <CloseIcon size={16} />
              </IconButton>
            </Dialog.Close>
          </div>
          <p className={dialog.dialogText} id={`${id}-help`}>
            {user.deactivated
              ? 'Their account stays deactivated: the new password works once you activate them. Give it to them yourself.'
              : 'They are signed out everywhere; their access tokens keep working. Give them the new password yourself.'}
          </p>
          <form className={styles.accountForm} onSubmit={(e) => void submit(e)} noValidate>
            <input type="text" name="username" autoComplete="username" value={user.username} readOnly hidden />
            <label className={field.fieldLabel} htmlFor={`${id}-password`}>
              New password
            </label>
            <input
              ref={first}
              id={`${id}-password`}
              className={field.fieldInput}
              type="password"
              value={password}
              autoComplete="new-password"
              readOnly={busy}
              aria-invalid={error?.field === 'password' || undefined}
              aria-describedby={error?.field === 'password' ? `${id}-password-error` : `${id}-password-help`}
              onChange={(e) => {
                setPassword(e.target.value)
                setError(null)
              }}
              data-testid="reset-new-password"
            />
            {errorFor('password') ?? (
              <p className={field.fieldHelp} id={`${id}-password-help`}>
                At least 12 characters.
              </p>
            )}
            <label className={field.fieldLabel} htmlFor={`${id}-confirm`}>
              Confirm new password
            </label>
            <input
              ref={confirmRef}
              id={`${id}-confirm`}
              className={field.fieldInput}
              type="password"
              value={confirm}
              autoComplete="new-password"
              readOnly={busy}
              aria-invalid={error?.field === 'confirm' || undefined}
              aria-describedby={error?.field === 'confirm' ? `${id}-confirm-error` : undefined}
              onChange={(e) => {
                setConfirm(e.target.value)
                setError(null)
              }}
              data-testid="reset-confirm-password"
            />
            {errorFor('confirm')}
            {errorFor('form')}
            <div className={dialog.dialogActions}>
              <Dialog.Close asChild>
                <Button>
                  Cancel
                </Button>
              </Dialog.Close>
              <Button type="submit" kind="main" busy={busy} busyLabel="Resetting…" data-testid="confirm-reset-password">
                Reset password
              </Button>
            </div>
          </form>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  )
}
