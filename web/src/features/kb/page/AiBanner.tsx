import { SparkIcon } from '../../../ui/icons'
import styles from './AiBanner.module.css'

/** Says that a page is AI-tagged. `phone`: at the top of the page itself, as there is no top row to stand over. */
export function AiBanner({ phone }: { phone: boolean }) {
  return (
    <p className={styles.aiBanner} role="note" data-phone={phone || undefined} data-testid="ai-banner">
      <SparkIcon size={14} />
      Only AI is expected to change this page.
    </p>
  )
}
