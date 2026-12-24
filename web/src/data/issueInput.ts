// What the app checks before it sends a project or an issue.

import { LIMIT_COPY, MAX_NAME_LENGTH, nameLength, trimName } from './names'

/** A key prefix: 2–10 characters of A–Z and 0–9, starting with a letter. */
export function prefixProblem(prefix: string): string | null {
  if (prefix.length < 2) return 'Use at least 2 characters.'
  if (prefix.length > 10) return 'Use at most 10 characters.'
  if (!/^[A-Z]/.test(prefix)) return 'Start with a letter.'
  if (!/^[A-Z][A-Z0-9]*$/.test(prefix)) return 'Use only letters A–Z and digits.'
  return null
}

/** A key prefix suggested from a project name ("Build" → BLD, "Home Lab" → HL). */
export function suggestPrefix(name: string): string {
  const words = name
    .normalize('NFKD')
    .replace(/[̀-ͯ]/g, '')
    .toUpperCase()
    .split(/[^A-Z0-9]+/)
    .filter(Boolean)
  if (!words.length) return ''
  let out: string
  if (words.length === 1) {
    const w = words[0]
    const rest = [...w.slice(1)].filter((c) => !'AEIOU'.includes(c))
    out = (w[0] + rest.join('')).slice(0, 3)
    if (out.length < 3) out = w.slice(0, 3)
  } else {
    out = words
      .map((w) => w[0])
      .join('')
      .slice(0, 4)
  }
  out = out.replace(/^[0-9]+/, '')
  if (out.length < 2) out = (out + words.join('').replace(/^[0-9]+/, '')).slice(0, 3)
  return out.slice(0, 10)
}

/** Issue titles: trimmed, 1–50 characters, no control characters. */
export function titleProblem(title: string): string | null {
  const t = trimName(title)
  const n = nameLength(title)
  if (n === 0) return 'Give it a title.'
  if (n > MAX_NAME_LENGTH) return LIMIT_COPY.title
  if (/\p{Cc}/u.test(t)) return 'Titles can’t contain line breaks or control characters.'
  return null
}
