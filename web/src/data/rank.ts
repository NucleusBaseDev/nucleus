// Ranks of the order by hand (AD-12), compared as text like the server does.
// The server makes the stored ones (internal/issues/rank.go); these stand in
// until its answer comes, so they only have to sort in the right place.

const WHOLE = 12

/** A rank before `rank`, with none of the cached ones needed in between. */
export function rankAbove(rank: string): string {
  if (!rank) return '5'.padEnd(WHOLE, '0')
  const whole = rank.slice(0, WHOLE)
  if (rank.length > WHOLE) return whole
  return String(Math.max(0, Number(whole) - 1)).padStart(WHOLE, '0')
}

/** A rank after `after` and before `before`, right next to `after`; undefined when neither is known. */
export function rankBetween(after: string | undefined, before: string | undefined): string | undefined {
  if (!after) return before ? rankAbove(before) : undefined
  // Two that crossed meanwhile: below the first, as the server decides.
  const end = before && before > after ? before : undefined
  let zeros = ''
  while (end && `${after}${zeros}V` >= end) zeros += '0'
  return `${after}${zeros}V`
}
