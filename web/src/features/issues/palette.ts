/** The curated palette (DESIGN Colors → Curated palette). */
const PALETTE = ['jade', 'amber', 'violet', 'sky', 'rose', 'moss'] as const

/** A project's (or workspace's) palette slot: a stable hash of its id, so colors never shift as more are added. */
export function paletteOf(projectId: string) {
  let h = 0
  for (const c of projectId) h = (h * 31 + c.charCodeAt(0)) >>> 0
  return PALETTE[h % PALETTE.length]
}
