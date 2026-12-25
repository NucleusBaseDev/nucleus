import { Kbd } from '../../ui/Kbd'
import type { Versioning } from './useVersioning'
import bar from '../../ui/barButton.module.css'
import styles from './VersionControls.module.css'

/** The Save status's "⌘S Save version" control and the History toggle. */
export function VersionControls({ v, disabled }: { v: Versioning; disabled?: boolean }) {
  return (
    <span className={styles.versionControls}>
      <span className={styles.divider} aria-hidden="true" />
      {!v.readOnly && <button type="button" className={bar.barButton} onClick={() => void v.save()} disabled={disabled} aria-keyshortcuts="Meta+S Control+S" data-testid="save-version">
        <Kbd>⌘S</Kbd> Save version
      </button>}
      <button type="button" className={bar.barButton} aria-pressed={v.open} onClick={v.toggle} data-testid="history-toggle">
        History
      </button>
    </span>
  )
}
