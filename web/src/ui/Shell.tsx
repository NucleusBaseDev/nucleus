import { useState, type ReactNode } from 'react'
import { announce } from './announce'
import { useQueryClient } from '@tanstack/react-query'
import { Link, useNavigate } from '@tanstack/react-router'
import { motion, useReducedMotion } from 'motion/react'
import { Separator } from 'radix-ui'
import { useHealth, useSession, signOut } from '../data/queries'
import { AccountSheet } from './AccountAppearance'
import { Lockup } from './Logo'

/**
 * Branded placeholder shell: the room, one floating content box, the Core N
 * lockup, the brand line, the server status and sign-out. Later stories add
 * the rail. `palette` is the command palette, shown to a signed-in user.
 */
export function Shell({ palette, children }: { palette?: ReactNode; children: ReactNode }) {
  const health = useHealth()
  const session = useSession()
  const qc = useQueryClient()
  const navigate = useNavigate()
  const reduceMotion = useReducedMotion()
  const state = health.isPending ? 'pending' : health.isError ? 'error' : 'ok'
  const label = health.isPending ? 'checking' : health.isError ? 'unreachable' : health.data.status
  const user = session.data?.user

  const [signOutError, setSignOutError] = useState<string | null>(null)
  const onSignOut = async () => {
    try {
      await signOut(qc)
      setSignOutError(null)
      void navigate({ to: '/login' })
    } catch {
      // Still signed in: say so and stay.
      const msg = "Couldn't sign out. Try again."
      setSignOutError(msg)
      announce(msg, 'assertive')
    }
  }

  return (
    <div className="room">
      {user && palette}
      <motion.main
        className="box"
        initial={reduceMotion ? false : { opacity: 0, y: 4 }}
        animate={{ opacity: 1, y: 0 }}
        transition={{ duration: 0.15 }}
      >
        <header className="box-header">
          <p className="brand">
            <Lockup size={22} />
          </p>
          <p className="brand-line">Your work has a home</p>
          <div className="box-account">
            <p className="server">
              Server{' '}
              <span className="server-status" data-state={state} data-testid="server-status">
                {label}
              </span>
            </p>
            {user && (
              <>
                <span className="account-name" data-testid="account-name">
                  @{user.username}
                </span>
                <AccountSheet />
                {user.root && <Link to="/audit" search={{}} className="btn-ghost">Audit log</Link>}
                <Link to="/settings/accessibility" search={{}} className="btn-ghost">Accessibility</Link>
                <Link to="/settings/password" search={{}} className="btn-ghost">Password</Link>
                <button type="button" className="btn-ghost" onClick={onSignOut} aria-describedby={signOutError ? 'sign-out-error' : undefined}>
                  Sign out
                </button>
                {signOutError && (
                  <span id="sign-out-error" className="sign-out-error" data-testid="sign-out-error">
                    {signOutError}
                  </span>
                )}
              </>
            )}
          </div>
        </header>
        <Separator.Root className="box-rule" decorative />
        <div className="box-content">{children}</div>
      </motion.main>
    </div>
  )
}
