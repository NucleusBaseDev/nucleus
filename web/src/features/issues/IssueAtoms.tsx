import type { LabelJSON } from '../../data/client'
import { useSession } from '../../data/queries'
import { formatDue } from '../../ui/dates'
import { CalendarIcon } from '../../ui/icons'
import { LabelDot } from '../../ui/LabelDot'
import { paletteOf } from '../../ui/paletteOf'

// Issue atoms for the assignee, labels and due date (DESIGN Issue atoms;
// FR-41): shared by the attribute sidebar and the list rows. Every atom has
// a text equivalent.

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
