import type { StatusLook } from './statusLook'
import styles from './StatusIcon.module.css'

/**
 * The 17px status icon (DESIGN Issue atoms; Colors, Status): the status color
 * plus its own glyph shape, so status never relies on color alone: backlog
 * dashed ring, unstarted empty ring, started half-filled ring, a later started
 * one three quarters, one that waits for a person a violet ring with a tick,
 * done filled tick (with the special tick glow). `statusLook` gives `category`
 * and `shape`. Its accessible name is the status in words; pass label={null}
 * where a control already names it.
 */
export function StatusIcon({ category, shape, label, size = 17 }: StatusLook & { label: string | null; size?: number }) {
  const a11y = label === null ? { 'aria-hidden': true as const } : { role: 'img', 'aria-label': label }
  return (
    <svg className={styles.icon} data-testid="status-icon" data-category={category} data-shape={shape} width={size} height={size} viewBox="0 0 16 16" focusable="false" {...a11y}>
      {category === 'done' && shape !== 'waits' ? (
        <>
          <circle cx="8" cy="8" r="7" fill="currentColor" />
          <path d="M5 8.2l2 2 4-4.2" fill="none" stroke="var(--on-accent)" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round" />
        </>
      ) : (
        <>
          <circle cx="8" cy="8" r="6" fill="none" stroke="currentColor" strokeWidth="1.6" strokeDasharray={category === 'backlog' && !shape ? '2.4 2.1' : undefined} />
          {shape === 'waits' ? (
            <path d="M5.4 8.2l1.8 1.8 3.5-3.7" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round" />
          ) : shape === 'later' ? (
            <path d="M8 8V4a4 4 0 1 1-4 4z" fill="currentColor" />
          ) : (
            category === 'started' && <path d="M8 4a4 4 0 0 1 0 8z" fill="currentColor" />
          )}
        </>
      )}
    </svg>
  )
}
