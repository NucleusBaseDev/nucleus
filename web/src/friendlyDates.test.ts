// @vitest-environment node
import { expect, it } from 'vitest'

// Dates read the same everywhere (EXPERIENCE.md, Dates and times): ui/dates.ts
// writes them and ui/DateText.tsx draws them, with the full date on hover, focus
// and a long press, and for screen readers. This names every other file in the
// app that formats a date, draws a <time> or takes the words without the component.
// Test files and stories are left out.

type Files = Record<string, string>

const SHARED = new Set(['ui/dates.ts', 'ui/DateText.tsx', 'ui/useDueWords.ts'])

/** What may still do so, as `file what`, with its reason. An entry no longer needed fails too. */
const ALLOWED: Record<string, string> = {
  'data/changeWords.ts formatFullDate': 'a value an item had, with its year, in the middle of a sentence',
  'features/auth/Login.tsx DateTimeFormat': "reads the browser's zone to send it with the sign-in",
  'features/issues/issue/useAttributeEdits.ts formatLongDate': 'an announcement: words only, in full',
  'ui/DatePicker.tsx formatFullDate': "a field's own value, with its year",
  'ui/MonthGrid.tsx DateTimeFormat': "reads the browser's language",
  'ui/MonthGrid.tsx formatLongDate': 'the accessible name of a day in the calendar',
  'ui/MonthGrid.tsx formatMonth': "the calendar's heading",
}

const WAYS = /\b(DateTimeFormat|RelativeTimeFormat|toLocale(?:Date|Time)?String|to(?:Date|Time|UTC|GMT)String|format(?:Clock|Date|Day|Due|Moment|Since|Exact|LongDate|LongMoment|FullDate|Month))\b|<(time)\b|\b(ago)\b/g

function ways(code: string): { what: string; line: number }[] {
  // Comments may speak of a date; a line break inside one still counts.
  const plain = code.replace(/\/\*[\s\S]*?\*\/|(?<=^|\s)\/\/.*$/gm, (c) => c.replace(/[^\n]/g, ' '))
  return [...plain.matchAll(WAYS)].map((m) => ({ what: m[1] ?? m[2] ?? m[3], line: plain.slice(0, m.index).split('\n').length }))
}

function problems(files: Files, allowed: string[]): string[] {
  const left = new Set(allowed)
  const out: string[] = []
  for (const [file, code] of Object.entries(files)) {
    if (/\.(test|stories|d|gen)\.tsx?$/.test(file) || SHARED.has(file)) continue
    for (const { what, line } of ways(code)) {
      left.delete(`${file} ${what}`)
      if (!allowed.includes(`${file} ${what}`)) out.push(`${file}:${line} writes a date itself (${what}): use DateText from ui`)
    }
  }
  for (const entry of left) out.push(`no longer needed: ${entry}`)
  return out
}

const sources = Object.fromEntries(
  Object.entries(import.meta.glob(['./**/*.tsx', './**/*.ts'], { query: '?raw', import: 'default', eager: true }) as Files).map(([path, code]) => [path.slice(2), code]),
)

it('writes every date through DateText', () => {
  // A broken scan would pass without reading anything.
  expect(ways(sources['ui/dates.ts']).length).toBeGreaterThan(5)
  expect(problems(sources, Object.keys(ALLOWED))).toEqual([])
})

it.each([
  ['a date in the browser’s own words', 'new Date(at).toLocaleDateString()', 'toLocaleDateString'],
  ['a formatter', 'new Intl.DateTimeFormat()', 'DateTimeFormat'],
  ['the words without the component', 'formatDue(date)', 'formatDue'],
  ['its own relative time', '`${m} min ago`', 'ago'],
  ['its own element', '<time dateTime={at}>', 'time'],
])('refuses %s', (_, code, what) => {
  expect(problems({ 'features/x/X.tsx': `\n${code}` }, [])).toEqual([`features/x/X.tsx:2 writes a date itself (${what}): use DateText from ui`])
  expect(problems({ 'features/x/X.tsx': code }, [`features/x/X.tsx ${what}`])).toEqual([])
})

it('reads code and not comments, and names an entry that is no longer needed', () => {
  expect(problems({ 'features/x/X.tsx': '// 5 min ago\n/* a <time> */ <DateText at={at} />' }, ['features/x/X.tsx time'])).toEqual(['no longer needed: features/x/X.tsx time'])
})
