import { useRouterState } from '@tanstack/react-router'
import { useContext, useRef, useState, type ReactNode, type RefObject } from 'react'
import { createPortal } from 'react-dom'
import { useHeadingFocus } from './focus'
import { PhoneHeaderContext } from './phoneHeader'
import styles from './AreaHeading.module.css'

/**
 * The heading of a screen inside an area that names itself, such as Settings
 * (DESIGN Settings): small, in the content, under the area's large title; on
 * the phone in the header row. It takes the focus that a navigation hands over.
 */
export function AreaHeading({ id, title, first = false, headingRef, children }: {
  id?: string
  title: string
  /** The phone's first screen of the area, which has the area's own name. */
  first?: boolean
  /** For a screen that moves the focus to its heading itself. */
  headingRef?: RefObject<HTMLHeadingElement | null>
  /** The screen's own button, at the right; on the phone it stays in the content. */
  children?: ReactNode
}) {
  const own = useRef<HTMLHeadingElement>(null)
  const ref = headingRef ?? own
  const path = useRouterState({ select: (s) => s.location.pathname })
  const [mine] = useState(path)
  // The screen being left still renders with the next one's address.
  useHeadingFocus(ref, path === mine)
  const phone = useContext(PhoneHeaderContext)
  const heading = <h1 className={styles.title} id={id} ref={ref} tabIndex={-1} data-first={first || undefined}>{title}</h1>
  if (phone) {
    return (
      <>
        {phone.title && createPortal(heading, phone.title)}
        {children && <div className={styles.headingRow}>{children}</div>}
      </>
    )
  }
  return <div className={styles.headingRow}>{heading}{children}</div>
}
