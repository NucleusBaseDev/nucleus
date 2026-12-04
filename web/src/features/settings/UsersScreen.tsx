import { useQueryClient } from '@tanstack/react-query'
import { Dialog } from 'radix-ui'
import { useId, useRef, useState, type FormEvent } from 'react'
import { accountErrorCopy, createUser, useUsers } from '../../data/access'
import { ApiError, newId } from '../../data/client'
import { relativeTime } from '../../data/history'
import { useSession } from '../../data/queries'
import { announce } from '../../ui/announce'
import { useHeadingFocus } from '../../ui/focus'
import { CloseIcon, PlusIcon } from '../../ui/icons'
import '../issues/issues.css'
import '../kb/kb.css'
import './settings.css'

/**
 * Instance settings › Users (EXPERIENCE Instance settings › Users, FR-8):
 * root sees every account; another admin sees the people who hold a role
 * somewhere they administer and the accounts they created (owner decision
 * 2026-12-04), newest last. Root and admins add a user with a username
 * and an initial password, which they hand over themselves. Root's own row
 * shows only to root, as "root · You", with no actions. Deactivate and
 * reset password are not built yet.
 */
export function UsersScreen() {
  const heading = useRef<HTMLHeadingElement>(null)
  const addButton = useRef<HTMLButtonElement>(null)
  useHeadingFocus(heading)
  const users = useUsers()
  const root = !!useSession().data?.user?.root
  const [adding, setAdding] = useState(false)
  const refused = users.error instanceof ApiError && users.error.code === 'forbidden'

  return (
    <section className="settings" aria-labelledby="users-title" data-testid="users-screen">
      <div className="settings-head">
        <h1 className="settings-title" id="users-title" ref={heading} tabIndex={-1}>
          Users
        </h1>
        {!refused && (
          <button ref={addButton} type="button" className="btn-primary" onClick={() => setAdding(true)} data-testid="add-user">
            <PlusIcon size={14} /> Add user
          </button>
        )}
      </div>
      <p className="settings-lead">
        {root
          ? 'People who can sign in to this Nucleus.'
          : 'People with a role in what you administer, and the people you added.'}{' '}
        A new user sees nothing until someone gives them a role in Members.
      </p>
      {users.isPending ? (
        <p className="token-note">Loading…</p>
      ) : refused ? (
        <p className="token-note">Only root and admins manage users.</p>
      ) : users.isError ? (
        <p className="token-note">
          Couldn’t load users.{' '}
          <button type="button" className="tree-note-btn" onClick={() => void users.refetch()}>
            Retry
          </button>
        </p>
      ) : (
        <ul className="token-list" data-testid="user-list">
          {users.data.map((u) => (
            <li key={u.id} className="token-row" data-testid="user-row" data-deactivated={u.deactivated || undefined}>
              <div className="token-text">
                <p className="token-head">
                  <span className="token-name">{u.username}</span>
                  {(u.root || u.you) && (
                    <span className="token-hint">
                      {[u.root && 'root', u.you && 'You'].filter(Boolean).join(' · ')}
                    </span>
                  )}
                </p>
                <p className="token-meta">
                  <span>Added {relativeTime(u.createdAt)}</span>
                  {u.noAccess && <span data-testid="user-no-access">No access yet</span>}
                  {u.deactivated && <span>Deactivated</span>}
                </p>
              </div>
            </li>
          ))}
        </ul>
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
      const field = typeof reason === 'string' && reason.startsWith('password') ? 'password' : typeof reason === 'string' && reason.startsWith('username') ? 'username' : 'form'
      // EXPERIENCE: "Username taken" shows inline; the dialog stays open.
      setError({ field, text: reason === 'username_taken' ? 'Username taken' : accountErrorCopy(err) })
      announce(accountErrorCopy(err), 'assertive')
      if (field === 'username') nameInput.current?.focus()
    } finally {
      setBusy(false)
    }
  }

  const errorFor = (field: 'username' | 'password' | 'form') =>
    error?.field === field ? (
      <p className="field-error" id={`${id}-${field}-error`} data-testid={`${field}-error`}>
        {error.text}
      </p>
    ) : null

  return (
    <Dialog.Root open onOpenChange={(o) => !o && onClose()}>
      <Dialog.Portal>
        <Dialog.Overlay className="sheet-scrim" />
        <Dialog.Content
          className="dialog"
          aria-describedby={`${id}-help`}
          data-testid="add-user-dialog"
          onOpenAutoFocus={(e) => {
            e.preventDefault()
            nameInput.current?.focus()
          }}
        >
          <div className="dialog-head">
            <Dialog.Title className="dialog-title">Add user</Dialog.Title>
            <Dialog.Close className="icon-btn" aria-label="Close">
              <CloseIcon size={16} />
            </Dialog.Close>
          </div>
          <p className="dialog-text" id={`${id}-help`}>
            Give them the username and password yourself. They see nothing until you give them a role.
          </p>
          <form className="account-form" onSubmit={(e) => void submit(e)} noValidate>
            <label className="field-label" htmlFor={`${id}-name`}>
              Username
            </label>
            <input
              ref={nameInput}
              id={`${id}-name`}
              className="field-input"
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
            <label className="field-label" htmlFor={`${id}-password`}>
              Initial password
            </label>
            <input
              id={`${id}-password`}
              className="field-input"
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
              <p className="field-help" id={`${id}-password-help`}>
                At least 12 characters.
              </p>
            )}
            {errorFor('form')}
            <div className="dialog-actions">
              <Dialog.Close className="btn-ghost" type="button">
                Cancel
              </Dialog.Close>
              <button type="submit" className="btn-primary" aria-disabled={busy || undefined} data-testid="confirm-add-user">
                {busy ? 'Adding…' : 'Add user'}
              </button>
            </div>
          </form>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  )
}
