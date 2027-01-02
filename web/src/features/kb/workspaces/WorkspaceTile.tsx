import type { CSSProperties } from 'react'
import { paletteOf } from '../../../ui/paletteOf'
import { classes } from '../../../ui/classes'
import styles from './WorkspaceTile.module.css'

const initial = (name: string) => [...name.trim()][0]?.toUpperCase() ?? 'W'

/** A workspace's or organization's tile: its initial in near-black on its palette color. */
export function WorkspaceTile({ id, name, size = 22, className }: { id: string; name: string; size?: number; className?: string }) {
  const style = { width: size, height: size, '--wc': `var(--palette-${paletteOf(id)})` } as CSSProperties
  return (
    <span className={classes(styles.workspaceTile, className)} style={style} aria-hidden="true">
      {initial(name)}
    </span>
  )
}
