// The order folders and pages are listed in: the server's (kb.CompareNames in
// internal/kb/name_order.go), not the browser language's, so every screen,
// browser and agent sees one order. Both are tested with
// internal/kb/testdata/name-order.json.

/** What a name sorts by: its letters without case and accents, then with accents. */
type NameKey = { name: string; letters: string; folded: string }

/** A name without case, as the server's kb.FoldName: full Unicode folding, which browsers don't offer. Only Cherokee letters can differ. */
function foldName(name: string): string {
  return (
    name
      .normalize('NFC')
      // Up and down again folds letters with two small forms; the dotless i has to stay apart from i.
      .replace(/[^ı]+/g, (s) => s.toLowerCase().toUpperCase().toLowerCase())
      .replace(/ς/g, 'σ')
      .normalize('NFC')
  )
}

// oxlint-disable-next-line no-control-regex
const ASCII = /^[\0-\x7F]*$/

function nameKey(name: string): NameKey {
  if (ASCII.test(name)) {
    const folded = name.toLowerCase()
    return { name, letters: folded, folded }
  }
  const folded = foldName(name)
  return { name, folded, letters: folded.normalize('NFD').replace(/[\u0300-\u036F]/g, '').normalize('NFC') }
}

const isDigit = (unit: number) => unit >= 48 && unit <= 57

/** Compares two UTF-16 units so that whole strings compare by code point: surrogates come last. */
function compareUnits(a: number, b: number): number {
  const place = (u: number) => (u < 0xd800 ? u : u < 0xe000 ? u + 0x2000 : u - 0x800)
  return place(a) - place(b)
}

function compareText(a: string, b: string): number {
  const length = Math.min(a.length, b.length)
  for (let i = 0; i < length; i++) {
    const c = compareUnits(a.charCodeAt(i), b.charCodeAt(i))
    if (c) return c
  }
  return a.length - b.length
}

/** Where the run of characters that starts at `from` and passes the test ends. */
function runEnd(s: string, from: number, test: (unit: number) => boolean): number {
  let at = from
  while (at < s.length && test(s.charCodeAt(at))) at++
  return at
}

/** Letter by letter, and numbers by value; of equal numbers the one with fewer leading zeros first. */
function compareKeys(a: NameKey, b: NameKey): number {
  const [x, y] = [a.letters, b.letters]
  let [i, j, zeros] = [0, 0, 0]
  while (i < x.length && j < y.length) {
    const [u, v] = [x.charCodeAt(i), y.charCodeAt(j)]
    if (!isDigit(u) || !isDigit(v)) {
      if (u !== v) return compareUnits(u, v)
      i++
      j++
      continue
    }
    const [xFrom, yFrom] = [runEnd(x, i, (c) => c === 48), runEnd(y, j, (c) => c === 48)]
    const [xEnd, yEnd] = [runEnd(x, xFrom, isDigit), runEnd(y, yFrom, isDigit)]
    const value = xEnd - xFrom - (yEnd - yFrom) || compareText(x.slice(xFrom, xEnd), y.slice(yFrom, yEnd))
    if (value) return value
    zeros ||= xFrom - i - (yFrom - j)
    i = xEnd
    j = yEnd
  }
  return x.length - i - (y.length - j) || zeros || compareText(a.folded, b.folded)
}

/** Compares two folder or page names; 0 only when they are the same without case. */
export const compareNames = (a: string, b: string): number => compareKeys(nameKey(a), nameKey(b))

type Named = { name: string; id: string }

// A sort compares each row many times, and folding thousands of names again each time is slow.
const keys = new WeakMap<Named, NameKey>()

function keyOf(item: Named): NameKey {
  let key = keys.get(item)
  if (key?.name !== item.name) keys.set(item, (key = nameKey(item.name)))
  return key
}

/** Sorts folders, or pages, by name; equal names by id, so the order is the same on every load. */
export const byName = (a: Named, b: Named): number => compareKeys(keyOf(a), keyOf(b)) || compareText(a.id, b.id)

/** Orders folder paths as the tree shows them: a folder's own items before those of its folders. */
export function comparePaths(a: string[], b: string[]): number {
  for (let i = 0; i < Math.min(a.length, b.length); i++) {
    const c = compareNames(a[i], b[i])
    if (c) return c
  }
  return a.length - b.length
}
