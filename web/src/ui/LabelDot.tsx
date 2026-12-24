import type { LabelColor } from '../data/client'

/** Label colours in words, for screen readers. */
const LABEL_COLOR_NAME: Record<LabelColor, string> = {
  jade: 'Jade', amber: 'Amber', violet: 'Violet', sky: 'Sky', rose: 'Rose', moss: 'Moss', slate: 'Slate', red: 'Red',
}

/** A label's colour as a dot. `named` gives it the colour's name, for a place where no label name is written beside it. */
export function LabelDot({ color, named = false }: { color: LabelColor; named?: boolean }) {
  return named ? (
    <span className="label-dot" data-color={color} role="img" aria-label={LABEL_COLOR_NAME[color]} />
  ) : (
    <span className="label-dot" data-color={color} aria-hidden="true" />
  )
}
