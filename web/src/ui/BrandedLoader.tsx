import { useEffect } from 'react'
import { announce } from './announce'
import { Lockup } from './Logo'
import './loader.css'

/**
 * Branded loader (DESIGN components.branded-loader): the 36px Core N and the
 * NUCLEUS wordmark side by side, an indeterminate loading line below. Only the
 * core dot pulses. Announced once as "Loading"; the lockup itself is hidden
 * from assistive tech.
 */
export function BrandedLoader() {
  useEffect(() => {
    announce('Loading')
  }, [])
  return (
    <div className="branded-loader" data-testid="branded-loader" aria-hidden="true">
      <div className="branded-loader-lockup">
        <Lockup size={36} variant="loader" className="branded-loader-mark" decorative />
      </div>
      <div className="branded-loader-line">
        <i />
      </div>
    </div>
  )
}
