import type { StatusCategory } from '../data/client'
import styles from './StatusIcon.module.css'

/**
 * The 16px status icon (DESIGN Issue atoms): the status color plus its
 * category's own glyph shape, so status never relies on color alone:
 * backlog dashed ring, unstarted empty ring, started half-filled ring, done
 * filled tick (with the special tick glow). Its accessible name is the
 * status in words; pass label={null} where a control already names it.
 */
export function StatusIcon({ category, label, size = 16 }: { category: StatusCategory; label: string | null; size?: number }) {
  const a11y = label === null ? { 'aria-hidden': true as const } : { role: 'img', 'aria-label': label }
  return (
    <svg className={styles.icon} data-testid="status-icon" data-category={category} width={size} height={size} viewBox="0 0 16 16" focusable="false" {...a11y}>
      {category === 'done' ? (
        <>
          <circle cx="8" cy="8" r="7" fill="currentColor" />
          <path d="M5 8.2l2 2 4-4.2" fill="none" stroke="var(--on-accent)" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round" />
        </>
      ) : (
        <>
          <circle cx="8" cy="8" r="6" fill="none" stroke="currentColor" strokeWidth="1.6" strokeDasharray={category === 'backlog' ? '2.4 2.1' : undefined} />
          {category === 'started' && <path d="M8 4a4 4 0 0 1 0 8z" fill="currentColor" />}
        </>
      )}
    </svg>
  )
}
