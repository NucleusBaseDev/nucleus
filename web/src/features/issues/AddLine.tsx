import styles from './AddLine.module.css'
import type { useAddLine } from './useAddLine'

/**
 * What an issue doesn't have yet, as one line: "+ Sub-issue", "+ Link issue",
 * "+ Link page" (FEN-328). It is gone when every section has something.
 */
export function AddLine({ places }: { places: ReturnType<typeof useAddLine> }) {
  return (
    <div className={styles.line} data-testid="add-line">
      <span ref={places.setSub} />
      <span ref={places.setIssue} />
      <span ref={places.setPage} />
    </div>
  )
}
