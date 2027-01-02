import type { ReactNode } from 'react'
import styles from './Pill.module.css'

/**
 * What a state asks for: a person ("To check"), or a look because nothing
 * happens ("Quiet for 26 h"). In Settings, where a value comes from: "set" here,
 * or "neutral" for another level.
 */
export type PillTone = 'waits' | 'quiet' | 'set' | 'neutral'

/** A state in a word or two, in a colored pill (DESIGN, Pill). Its words say it all: the color only helps. */
export function Pill({ tone, icon, children, 'data-testid': testId }: {
  tone: PillTone
  /** 12px, before the words. */
  icon?: ReactNode
  children: ReactNode
  'data-testid'?: string
}) {
  return (
    <span className={styles.pill} data-tone={tone} data-testid={testId}>
      {icon}
      <span className={styles.words}>{children}</span>
    </span>
  )
}
