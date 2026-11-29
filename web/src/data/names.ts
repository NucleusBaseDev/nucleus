// Folder and page names and issue titles are capped as the server measures
// them: NFC code points, with surrounding whitespace and format characters
// trimmed (Go unicode.IsSpace, which includes U+0085, and Cf).

export const MAX_NAME_LENGTH = 50

/** What a capped field says when it refuses text. */
export const LIMIT_COPY = {
  name: `Names can be up to ${MAX_NAME_LENGTH} characters.`,
  title: `Titles can be up to ${MAX_NAME_LENGTH} characters.`,
} as const

export type NameKind = keyof typeof LIMIT_COPY

/** A name or title as the server stores it. */
export function trimName(s: string): string {
  return s.normalize('NFC').replace(/^[\s\u0085\p{Cf}]+|[\s\u0085\p{Cf}]+$/gu, '')
}

/** The length the server counts. */
export const nameLength = (s: string) => [...trimName(s)].length

// Older browsers without Intl.Segmenter split by code point.
const segmenter = typeof Intl.Segmenter === 'function' ? new Intl.Segmenter() : null

/** The user-perceived characters of a string, each with where it starts. */
function characters(s: string): { segment: string; index: number }[] {
  if (segmenter) return [...segmenter.segment(s)]
  let index = 0
  return [...s].map((segment) => {
    const at = index
    index += segment.length
    return { segment, index: at }
  })
}

/** A capped field's content after an edit, and where its caret goes. `refused`: some of the edit did not fit. */
export type CappedEdit = { value: string; caret: number; refused: boolean }

/**
 * What a capped field holds after an edit took it from `prev` to `next`,
 * leaving the caret at `caret`: `next` when it fits, else `prev` with as much
 * of the inserted text as fits, in whole characters (grapheme clusters). An
 * edit of which nothing fits leaves `prev`, so no text is ever lost to a
 * refusal. A value already over the cap may still be shortened.
 */
export function capEdit(prev: string, next: string, caret: number, max = MAX_NAME_LENGTH): CappedEdit {
  const length = nameLength(next)
  if (length <= max || length <= nameLength(prev)) return { value: next, caret, refused: false }
  // The inserted text lies between the unchanged head and the unchanged tail (the text after the caret).
  const end = Math.max(0, Math.min(caret, next.length))
  let tail = next.length - end
  if (!prev.endsWith(next.slice(end))) {
    tail = 0
    while (tail < prev.length && tail < next.length && prev[prev.length - 1 - tail] === next[next.length - 1 - tail]) tail++
  }
  let head = 0
  while (head < Math.min(prev.length, next.length) - tail && prev[head] === next[head]) head++
  // Widened to whole characters, so none is split.
  const bounds = [...characters(next).map((c) => c.index), next.length]
  const start = bounds.reduce((found, b) => (b <= head ? b : found), 0)
  const stop = bounds.find((b) => b >= next.length - tail) ?? next.length
  const before = next.slice(0, start)
  const after = next.slice(stop)
  let fitted = ''
  for (const { segment } of characters(next.slice(start, stop))) {
    if (nameLength(before + fitted + segment + after) > max) break
    fitted += segment
  }
  if (!fitted) return { value: prev, caret: Math.max(0, prev.length - after.length), refused: true }
  return { value: before + fitted + after, caret: before.length + fitted.length, refused: true }
}
