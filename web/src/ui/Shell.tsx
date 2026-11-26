import type { ReactNode } from 'react'
import { MotionConfig, motion } from 'motion/react'
import { Separator } from 'radix-ui'
import { useHealth } from '../data/queries'

/** Placeholder application shell: later stories add the rail and content. */
export function Shell({ children }: { children: ReactNode }) {
  const health = useHealth()
  const state = health.isPending ? 'pending' : health.isError ? 'error' : 'ok'
  const label = health.isPending ? 'checking' : health.isError ? 'unreachable' : health.data.status

  return (
    <MotionConfig reducedMotion="user">
      <div className="shell">
        <motion.main
          className="shell-box"
          initial={{ opacity: 0, y: 4 }}
          animate={{ opacity: 1, y: 0 }}
          transition={{ duration: 0.15 }}
        >
          <h1 className="shell-title">Nucleus</h1>
          <p className="shell-muted">
            Server: <span className="shell-status" data-state={state} data-testid="server-status">{label}</span>
          </p>
          <Separator.Root className="shell-rule" decorative />
          {children}
        </motion.main>
      </div>
    </MotionConfig>
  )
}
