import { useEffect } from 'react'
import { announce } from './announce'
import { Lockup } from './Logo'
import './loader.css'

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
    <div className="load-error" data-testid="load-error">
      <Lockup size={36} />
      <p>{message}</p>
      <button type="button" className="btn-primary" onClick={onRetry}>
        Retry
      </button>
    </div>
  )
}
