import { Button } from '../../ui/Button'
import { Kbd } from '../../ui/Kbd'
import type { Versioning } from './useVersioning'
import styles from './VersionControls.module.css'

/** The Save status's "⌘S Save version" control and the History toggle. */
export function VersionControls({ v, unavailable }: { v: Versioning; unavailable?: string }) {
  return (
    <span className={styles.versionControls}>
      <span className={styles.divider} aria-hidden="true" />
      {!v.readOnly && <Button kind="quiet" size="small" onClick={() => void v.save()} unavailable={unavailable} aria-keyshortcuts="Meta+S Control+S" data-testid="save-version">
        <Kbd>⌘S</Kbd> Save version
      </Button>}
      <Button kind="quiet" size="small" aria-pressed={v.open} onClick={v.toggle} data-testid="history-toggle">
        History
      </Button>
    </span>
  )
}
