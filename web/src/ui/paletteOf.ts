/** The curated palette (DESIGN Colors → Curated palette). */
const PALETTE = ['jade', 'amber', 'violet', 'sky', 'rose', 'moss'] as const

/** The palette slot of a project, a workspace or a person: a stable hash of its id, so colors never shift as more are added. */
export function paletteOf(id: string) {
  let h = 0
  for (const c of id) h = (h * 31 + c.charCodeAt(0)) >>> 0
  return PALETTE[h % PALETTE.length]
}
