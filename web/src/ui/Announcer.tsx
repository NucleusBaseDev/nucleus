import { useEffect, useState } from 'react'
import { subscribeAnnouncer } from './announce'
import srOnly from './srOnly.module.css'

/** The app's two live regions, fed only by announce() (ui/announce.ts). */
export function Announcer() {
  const [polite, setPolite] = useState('')
  const [assertive, setAssertive] = useState('')
  useEffect(
    () =>
      subscribeAnnouncer((text, politeness) => {
        // Clear, then set on the next frame, so a repeated message is read again.
        const set = politeness === 'assertive' ? setAssertive : setPolite
        set('')
        requestAnimationFrame(() => set(text))
      }),
    [],
  )
  return (
    <>
      <div className={srOnly.srOnly} role="status" aria-live="polite" aria-atomic="true" data-testid="announcer">
        {polite}
      </div>
      <div className={srOnly.srOnly} role="alert" aria-live="assertive" aria-atomic="true">
        {assertive}
      </div>
    </>
  )
}
