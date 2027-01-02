import { useState, type ReactNode } from 'react'
import { Button } from './Button'
import { buttonLook } from './buttonLook'
import { announce } from './announce'
import { useQueryClient } from '@tanstack/react-query'
import { Link, useNavigate } from '@tanstack/react-router'
import { motion, useReducedMotion } from 'motion/react'
import { Separator } from 'radix-ui'
import { useHealth, useSession, signOut } from '../data/queries'
import { RailThemeButton } from './AccountAppearance'
import { requestHeadingFocusFrom } from './focus'
import { Lockup } from './Logo'
import styles from './Shell.module.css'

/**
 * Branded placeholder shell: the room, one floating content box, the Core N
 * lockup, the brand line, the server status and sign-out. Later stories add
 * the rail. `palette` is the command palette, shown to a signed-in user.
 */
export function Shell({ palette, wide, children }: {
  palette?: ReactNode
  /** The content is more than a column of text, such as Settings with its side menu. */
  wide?: boolean
  children: ReactNode
}) {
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
    <div className={styles.room}>
      {user && palette}
      <motion.main
        className={styles.shellBox}
        data-testid="shell-box"
        initial={reduceMotion ? false : { opacity: 0, y: 4 }}
        animate={{ opacity: 1, y: 0 }}
        transition={{ duration: 0.15 }}
      >
        <header className={styles.boxHeader}>
          <p className={styles.brand}>
            <Lockup size={22} />
          </p>
          <p className={styles.brandLine}>Your work has a home</p>
          <div className={styles.boxAccount}>
            <p className={styles.serverLine}>
              Server{' '}
              <span className={styles.serverStatus} data-state={state} data-testid="server-status">
                {label}
              </span>
            </p>
            {user && (
              <>
                <span className={styles.accountName} data-testid="account-name">
                  @{user.username}
                </span>
                <RailThemeButton />
                <Link to="/settings" search={{}} className={buttonLook()} onClick={requestHeadingFocusFrom} data-testid="settings-link">Settings</Link>
                <Button onClick={onSignOut} aria-describedby={signOutError ? 'sign-out-error' : undefined}>
                  Sign out
                </Button>
                {signOutError && (
                  <span id="sign-out-error" className={styles.signOutError} data-testid="sign-out-error">
                    {signOutError}
                  </span>
                )}
              </>
            )}
          </div>
        </header>
        <Separator.Root className={styles.boxRule} decorative />
        <div className={styles.boxContent} data-wide={wide || undefined}>{children}</div>
      </motion.main>
    </div>
  )
}
