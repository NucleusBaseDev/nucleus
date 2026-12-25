import type { Priority } from '../data/client'
import styles from './PriorityIcon.module.css'

const BARS: Partial<Record<Priority, number>> = { none: 0, low: 1, medium: 2, high: 3 }

/**
 * The 16px priority icon (DESIGN Issue atoms, "Priority bars"): three 3px
 * bars rising, filled `ink-2` up to the level and empty `hairline-strong`
 * above it. Urgent is its own shape, a filled square with "!" in `danger`,
 * so it never relies on color alone. Its accessible name is the priority in
 * words; pass label={null} where a control already names it.
 */
export function PriorityIcon({ priority, label, size = 16 }: { priority: Priority; label: string | null; size?: number }) {
  const a11y = label === null ? { 'aria-hidden': true as const } : { role: 'img', 'aria-label': label }
  return (
    <svg className={styles.icon} data-priority={priority} width={size} height={size} viewBox="0 0 16 16" focusable="false" {...a11y}>
      {priority === 'urgent' ? (
        <>
          <rect x="1.5" y="1.5" width="13" height="13" rx="3.5" fill="currentColor" />
          <path d="M8 4.5v4.6" stroke="var(--on-accent)" strokeWidth="1.8" strokeLinecap="round" />
          <circle cx="8" cy="11.6" r="1.05" fill="var(--on-accent)" />
        </>
      ) : (
        [0, 1, 2].map((k) => <rect key={k} className={k < (BARS[priority] ?? 0) ? styles.barOn : styles.bar} x={2 + k * 4.5} y={11 - k * 3.5} width="3" height={3 + k * 3.5} rx="1" />)
      )}
    </svg>
  )
}
