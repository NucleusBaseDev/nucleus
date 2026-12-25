import type { CSSProperties } from 'react'
import { paletteOf } from './paletteOf'
import styles from './ProjectTile.module.css'

/** A small rounded-square project tile in its palette color (color at 16% behind a solid dot); dashed for "New project". */
export function ProjectTile({ projectId, size = 22, dashed = false }: { projectId: string; size?: number; dashed?: boolean }) {
  const style = { '--pc': `var(--palette-${paletteOf(projectId)})`, width: size, height: size } as CSSProperties
  return <span className={styles.tile} data-dashed={dashed || undefined} style={style} aria-hidden="true" />
}
