import type { ReactNode } from 'react'
import { MotionConfig, motion, useReducedMotion } from 'motion/react'
import { Separator } from 'radix-ui'
import { useHealth } from '../data/queries'
import { Lockup } from './Logo'

/**
 * Branded placeholder shell: the room, one floating content box, the Core N
 * lockup, the brand line and the server status. Later stories add the rail.
 */
export function Shell({ children }: { children: ReactNode }) {
  const health = useHealth()
  const reduceMotion = useReducedMotion()
  const state = health.isPending ? 'pending' : health.isError ? 'error' : 'ok'
  const label = health.isPending ? 'checking' : health.isError ? 'unreachable' : health.data.status

  return (
    <MotionConfig reducedMotion="user">
      <div className="room">
        <motion.main
          className="box"
          initial={reduceMotion ? false : { opacity: 0, y: 4 }}
          animate={{ opacity: 1, y: 0 }}
          transition={{ duration: 0.15 }}
        >
          <header className="box-header">
            <h1 className="brand">
              <Lockup size={22} />
            </h1>
            <p className="brand-line">Your work has a home</p>
          </header>
          <p className="server">
            Server{' '}
            <span className="server-status" data-state={state} data-testid="server-status">
              {label}
            </span>
          </p>
          <Separator.Root className="box-rule" decorative />
          <div className="box-content">{children}</div>
        </motion.main>
      </div>
    </MotionConfig>
  )
}
