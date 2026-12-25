import type { CSSProperties } from 'react'
import { PlusIcon } from '../../../ui/icons'
import { paletteOf } from '../../../ui/paletteOf'
import { classes } from '../../../ui/classes'
import styles from './WorkspaceTile.module.css'

const initial = (name: string) => [...name.trim()][0]?.toUpperCase() ?? 'W'

/** A workspace's tile: its initial in white on its palette color; dashed (with a plus) for the "New" rows. */
export function WorkspaceTile({ id, name, size = 22, dashed = false, className }: { id: string; name: string; size?: number; dashed?: boolean; className?: string }) {
  const style = { width: size, height: size, fontSize: Math.round(size * 0.46), '--wc': dashed ? undefined : `var(--palette-${paletteOf(id)})` } as CSSProperties
  return (
    <span className={classes(styles.workspaceTile, className)} data-dashed={dashed || undefined} style={style} aria-hidden="true">
      {dashed ? <PlusIcon size={12} /> : initial(name)}
    </span>
  )
}
