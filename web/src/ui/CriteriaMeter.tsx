import styles from './CriteriaMeter.module.css'

/** With more criteria than this, the bars show the share that is done. */
const MOST_BARS = 8

type Props = {
  /** How many acceptance criteria are ticked. */
  done: number
  /** How many there are, at least 1. */
  total: number
}

/** How many bars are filled of `bars`: none only when nothing is done, and all only when everything is. */
function filled(done: number, total: number, bars: number): number {
  if (done <= 0) return 0
  if (done >= total) return bars
  return Math.min(bars - 1, Math.max(1, Math.round((done / total) * bars)))
}

/** How many of an issue's acceptance criteria are done: a short bar for each, then "3 of 5 done". */
export function CriteriaMeter({ done, total }: Props) {
  const bars = Math.min(total, MOST_BARS)
  const full = filled(done, total, bars)
  return (
    <span className={styles.meter} data-testid="criteria-meter">
      <span className={styles.bars} aria-hidden="true" data-testid="criteria-bars">
        {Array.from({ length: bars }, (_, k) => <span key={k} className={styles.bar} data-done={k < full ? '' : undefined} />)}
      </span>
      <span className={styles.words}>{done} of {total} done</span>
    </span>
  )
}
