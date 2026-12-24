// What the app checks before it sends a folder or page name, or a purpose.

import { LIMIT_COPY, MAX_NAME_LENGTH, nameLength, trimName } from './names'

/** Folder or page names: trimmed, 1–50 characters, no "/". */
export function nameProblem(name: string): string | null {
  const t = trimName(name)
  const n = nameLength(name)
  if (n === 0) return 'Give it a name.'
  if (n > MAX_NAME_LENGTH) return LIMIT_COPY.name
  if (t.includes('/')) return 'Names can’t contain “/”.'
  if (/\p{Cc}/u.test(t)) return 'Names can’t contain line breaks or control characters.'
  return null
}

/** The longest folder purpose, in characters. */
export const MAX_PURPOSE = 500

/** A folder purpose: one line of at most 500 characters; empty clears it. */
export function purposeProblem(purpose: string): string | null {
  const t = purpose.normalize('NFC').trim()
  if ([...t].length > MAX_PURPOSE) return `Purpose can be up to ${MAX_PURPOSE} characters.`
  if (/\p{Cc}/u.test(t)) return 'Purpose is one line, without control characters.'
  return null
}
