import type { LabelColor, LabelJSON } from '../../data/client'
import { useSession } from '../../data/queries'
import { formatDue } from '../../ui/dates'
import { CalendarIcon } from '../../ui/icons'

// Issue atoms for the assignee, labels and due date (DESIGN Issue atoms;
// FR-41): shared by the attribute sidebar and the list rows. Every atom has
// a text equivalent.

/** Label colours in words, for screen readers. */
const LABEL_COLOR_NAME: Record<LabelColor, string> = {
  jade: 'Jade', amber: 'Amber', violet: 'Violet', sky: 'Sky', rose: 'Rose', moss: 'Moss', slate: 'Slate', red: 'Red',
}

/** The palette colours other people's avatars take, one per user id, always the same. */
const PALETTE = ['jade', 'amber', 'violet', 'sky', 'rose', 'moss'] as const
function paletteOf(userId: string): (typeof PALETTE)[number] {
  let h = 0
  for (const c of userId) h = (h * 31 + c.charCodeAt(0)) >>> 0
  return PALETTE[h % PALETTE.length]
}

/**
 * A person's initial in a 20px circle (DESIGN Issue atoms): the viewer's own
 * in the tile gradient, everyone else's in a palette colour fixed by their
 * user id; no one is a dashed empty circle. Decorative: the name is always
 * written or labelled beside it.
 */
export function Avatar({ name, userId }: { name: string; userId: string }) {
  const me = useSession().data?.user?.id
  const color = !userId ? undefined : userId === me ? 'self' : paletteOf(userId)
  return (
    <span className="avatar-initial" data-color={color} data-empty={userId ? undefined : ''} aria-hidden="true">
      {userId && name ? [...name][0].toUpperCase() : ''}
    </span>
  )
}

export function LabelDot({ color, named = false }: { color: LabelColor; named?: boolean }) {
  return named ? (
    <span className="label-dot" data-color={color} role="img" aria-label={LABEL_COLOR_NAME[color]} />
  ) : (
    <span className="label-dot" data-color={color} aria-hidden="true" />
  )
}

/** A label as a chip: its dot and its name. */
export function LabelChip({ label }: { label: LabelJSON }) {
  return (
    <span className="label-chip">
      <LabelDot color={label.color} />
      {label.name}
    </span>
  )
}

/** The due date as written in lists ("Yesterday", "31 Dec"), with a calendar glyph, in a <time>. */
export function DueText({ date, late }: { date: string; late: boolean }) {
  return (
    <time className="due-text" dateTime={date} data-overdue={late ? '' : undefined}>
      <CalendarIcon size={12} />
      {formatDue(date)}
      {late && <span className="sr-only">, overdue</span>}
    </time>
  )
}
