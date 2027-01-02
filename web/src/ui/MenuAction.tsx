import { DropdownMenu } from 'radix-ui'
import { useId } from 'react'
import { classes } from './classes'
import menu from './menu.module.css'
import styles from './MenuAction.module.css'

/** An action of a menu that may do nothing now (DESIGN Drag → "⋯" menu). Without `run` it stays focusable and says why. */
export function MenuAction({ name, run, reason, testId }: {
  name: string
  run?: () => void
  /** Why it does nothing now, such as "First here". */
  reason: string
  testId?: string
}) {
  const id = useId()
  return (
    <DropdownMenu.Item
      className={classes(menu.menuItem, styles.action)}
      aria-disabled={!run || undefined}
      aria-describedby={run ? undefined : id}
      data-testid={testId}
      onSelect={(e) => (run ? run() : e.preventDefault())}
    >
      <span>{name}</span>
      {!run && <span id={id} className={styles.reason} aria-hidden="true">{reason}</span>}
    </DropdownMenu.Item>
  )
}
