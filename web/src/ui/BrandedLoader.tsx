import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import { createPortal } from 'react-dom'
import { announce } from './announce'
import { classes } from './classes'
import { Lockup } from './Logo'
import styles from './BrandedLoader.module.css'

/**
 * Branded loader (DESIGN components.branded-loader): the 36px Core N and the
 * NUCLEUS wordmark side by side, an indeterminate loading line below. Only the
 * core dot pulses. Announced once as "Loading"; the lockup itself is hidden
 * from assistive tech.
 */
export function BrandedLoader({ inline = false }: { inline?: boolean } = {}) {
  const anchor = useRef<HTMLSpanElement>(null)
  const [box, setBox] = useState<HTMLElement | null>(null)
  useLayoutEffect(() => {
    // Nested loaders (such as an evicted issue description) use the frame's
    // content box even when an inner container establishes its own positioning.
    // oxlint-disable-next-line react/set-state-in-effect
    setBox(anchor.current?.closest<HTMLElement>('#content') ?? null)
  }, [inline])
  useEffect(() => {
    announce('Loading')
  }, [])
  const loader = (
    <div className={classes(styles.brandedLoader, !inline && styles.centered)} data-testid="branded-loader" aria-hidden="true">
      <div className={styles.loaderLockup}>
        <Lockup size={36} variant="loader" className={styles.loaderMark} decorative />
      </div>
      <div className={styles.loaderLine}>
        <i />
      </div>
    </div>
  )
  if (inline) return loader
  return <><span ref={anchor} hidden />{box ? createPortal(loader, box) : loader}</>
}
