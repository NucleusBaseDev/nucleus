import type { LabelJSON } from '../data/client'
import { LabelDot } from './LabelDot'
import styles from './LabelChip.module.css'

/** An issue's label: its dot and its name. */
export function LabelChip({ label }: { label: LabelJSON }) {
  return (
    <span className={styles.label} data-testid="label-chip">
      <LabelDot color={label.color} className={styles.dot} />
      <span className={styles.name}>{label.name}</span>
    </span>
  )
}
