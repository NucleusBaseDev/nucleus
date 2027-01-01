import type { LinkHeading } from '../../../editor/links'

/** A heading with the lower ones that follow it. */
export type HeadingEntry = LinkHeading & { under: HeadingEntry[] }

/** The headings by level: a skipped level, such as an H3 right under an H1, is one step deeper. */
export function nestHeadings(headings: LinkHeading[]): HeadingEntry[] {
  const top: HeadingEntry[] = []
  const above: HeadingEntry[] = []
  for (const heading of headings) {
    const entry = { ...heading, under: [] }
    while (above.length && above[above.length - 1].level >= entry.level) above.pop()
    ;(above[above.length - 1]?.under ?? top).push(entry)
    above.push(entry)
  }
  return top
}
