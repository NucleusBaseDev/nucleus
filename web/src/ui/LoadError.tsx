import { useEffect } from 'react'
import { Button } from './Button'
import { announce } from './announce'
import { Lockup } from './Logo'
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
      <Button kind="main" onClick={onRetry}>
        Retry
      </Button>
    </div>
  )
}
