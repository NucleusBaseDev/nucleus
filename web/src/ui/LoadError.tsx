import { useEffect } from 'react'
import { announce } from './announce'
import { Lockup } from './Logo'
import button from './button.module.css'
import styles from './LoadError.module.css'

/**
 * Branded error view for a screen whose data could not load (the session or
 * the organizations): the lockup, one calm line and Retry.
 */
export function LoadError({ onRetry }: { onRetry: () => void }) {
  const message = "Nucleus can't be reached right now."
  useEffect(() => {
    announce(message, 'assertive')
  }, [])
  return (
    <div className={styles.loadError} data-testid="load-error">
      <Lockup size={36} />
      <p>{message}</p>
      <button type="button" className={button.primaryButton} onClick={onRetry}>
        Retry
      </button>
    </div>
  )
}
