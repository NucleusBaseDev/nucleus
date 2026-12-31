import { useId, useRef, useState, type FormEvent } from 'react'
import { changePassword, passwordErrorCopy } from '../../data/access'
import { ApiError } from '../../data/client'
import { useSession } from '../../data/queries'
import { announce } from '../../ui/announce'
import { useHeadingFocus } from '../../ui/focus'
import { LockIcon } from '../../ui/icons'
import { ErrorSlot, Field } from '../auth'
import { useScreenTitle } from '../../ui/screenTitle'
import settingsScreen from './settingsScreen.module.css'
import button from '../../ui/button.module.css'
import styles from './PasswordScreen.module.css'

const MIN = 12

type Problem = { field: 'current' | 'next' | 'confirm' | 'form'; text: string }

/**
 * Profile & password (EXPERIENCE Avatar menu, FR-9): change your own
 * password with the current one. Your other sessions end; this one and your
 * access tokens keep working. Errors show in place and the form keeps what
 * was typed. The fields are the sign-in fields, so password managers fill
 * and save them (a hidden username tells them whose password it is).
 */
export function PasswordScreen() {
  const heading = useRef<HTMLHeadingElement>(null)
  useHeadingFocus(heading)
  useScreenTitle('Password')
  const username = useSession().data?.user?.username ?? ''
  const id = useId()
  const currentRef = useRef<HTMLInputElement>(null)
  const nextRef = useRef<HTMLInputElement>(null)
  const confirmRef = useRef<HTMLInputElement>(null)
  const [current, setCurrent] = useState('')
  const [next, setNext] = useState('')
  const [confirm, setConfirm] = useState('')
  const [problem, setProblem] = useState<Problem | null>(null)
  const [done, setDone] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const errorId = `${id}-error`

  const fail = (p: Problem) => {
    setProblem(p)
    announce(p.text, 'assertive')
    const ref = p.field === 'current' ? currentRef : p.field === 'confirm' ? confirmRef : nextRef
    ref.current?.focus()
  }

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    if (busy) return
    setDone(null)
    if (!current) return fail({ field: 'current', text: 'Enter your current password.' })
    if ([...next].length < MIN) return fail({ field: 'next', text: `Passwords need at least ${MIN} characters.` })
    if (next !== confirm) return fail({ field: 'confirm', text: 'The new passwords don’t match.' })
    setBusy(true)
    setProblem(null)
    try {
      const r = await changePassword(current, next)
      const ended = r.sessionsEnded === 1 ? 'Your other session was signed out.' : r.sessionsEnded > 1 ? `Your ${r.sessionsEnded} other sessions were signed out.` : ''
      const text = `Password changed. ${ended}`.trim()
      setCurrent('')
      setNext('')
      setConfirm('')
      setDone(text)
      announce(text)
    } catch (err) {
      const reason = err instanceof ApiError ? err.details?.reason : undefined
      const field: Problem['field'] =
        reason === 'current_password' ? 'current' : typeof reason === 'string' && reason.startsWith('password') ? 'next' : 'form'
      fail({ field, text: passwordErrorCopy(err) })
    } finally {
      setBusy(false)
    }
  }

  const clear = () => {
    setProblem(null)
    setDone(null)
  }

  return (
    <section className={settingsScreen.settingsScreen} aria-labelledby="password-title" data-testid="password-screen">
      <h1 className={settingsScreen.screenTitle} id="password-title" ref={heading} tabIndex={-1}>
        Password
      </h1>
      <p className={settingsScreen.screenLead}>
        Changing your password signs you out everywhere else. This session and your access tokens keep working.
      </p>
      <form className={styles.passwordForm} onSubmit={(e) => void submit(e)} noValidate>
        <input type="text" name="username" autoComplete="username" value={username} readOnly hidden />
        <Field
          className={styles.firstField}
          id={`${id}-current`}
          label="Current password"
          icon={<LockIcon />}
          type="password"
          autoComplete="current-password"
          value={current}
          onChange={(e) => {
            setCurrent(e.target.value)
            clear()
          }}
          inputRef={currentRef}
          errorId={errorId}
          invalid={problem?.field === 'current'}
          readOnly={busy}
          reveal
          data-testid="current-password"
        />
        <Field
          id={`${id}-next`}
          label="New password"
          icon={<LockIcon />}
          type="password"
          autoComplete="new-password"
          help={`At least ${MIN} characters.`}
          value={next}
          onChange={(e) => {
            setNext(e.target.value)
            clear()
          }}
          inputRef={nextRef}
          errorId={errorId}
          invalid={problem?.field === 'next'}
          readOnly={busy}
          reveal
          data-testid="new-password"
        />
        <Field
          id={`${id}-confirm`}
          label="Confirm new password"
          icon={<LockIcon />}
          type="password"
          autoComplete="new-password"
          value={confirm}
          onChange={(e) => {
            setConfirm(e.target.value)
            clear()
          }}
          inputRef={confirmRef}
          errorId={errorId}
          invalid={problem?.field === 'confirm'}
          readOnly={busy}
          reveal
          data-testid="confirm-password"
        />
        <ErrorSlot id={errorId}>{problem?.text}</ErrorSlot>
        {done && (
          <p className={styles.passwordDone} role="status" data-testid="password-done">
            {done}
          </p>
        )}
        <div className={styles.passwordActions}>
          <button type="submit" className={button.primaryButton} aria-disabled={busy || undefined} data-testid="change-password">
            {busy ? 'Changing…' : 'Change password'}
          </button>
        </div>
      </form>
    </section>
  )
}
