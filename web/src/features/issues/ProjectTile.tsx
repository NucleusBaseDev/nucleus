import type { CSSProperties } from 'react'

/** The curated palette (DESIGN Colors → Curated palette). */
const PALETTE = ['jade', 'amber', 'violet', 'sky', 'rose', 'moss'] as const

/** A project's palette slot: a stable hash of its id, so colors never shift as projects are added. */
function paletteOf(projectId: string) {
  let h = 0
  for (const c of projectId) h = (h * 31 + c.charCodeAt(0)) >>> 0
  return PALETTE[h % PALETTE.length]
}

/** A small rounded-square project tile in its palette color (color at 16% behind a solid dot); dashed for "New project". */
export function ProjectTile({ projectId, size = 22, dashed = false }: { projectId: string; size?: number; dashed?: boolean }) {
  const style = { '--pc': `var(--palette-${paletteOf(projectId)})`, width: size, height: size } as CSSProperties
  return <span className="project-tile" data-dashed={dashed || undefined} style={style} aria-hidden="true" />
}
