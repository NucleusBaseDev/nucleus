import type { TitlesJSON } from '../../data/client'
import { compareNames } from '../../data/nameOrder'
import { CATALOG, GROUPS, type CommandId } from '../../ui/commands/catalog'
import type { BoundCommand } from '../../ui/commands/registry'

/** A page or issue the palette can open: from the title index, or the full-text search after it. */
export type ItemRow = { kind: 'page' | 'issue'; id: string; title: string; key?: string; where: string }

/** How many title matches the palette shows before the full-text results. */
export const TITLE_LIMIT = 8

const norm = (s: string) => s.toLowerCase().normalize('NFKC').replace(/\s+/g, ' ').trim()
const words = (s: string) => s.split(/[^\p{L}\p{N}]+/u).filter(Boolean)

/** Lower is better; undefined: no match. Every query word must start a word of the title, or appear in it. */
function titleScore(title: string, q: string, qWords: string[]): number | undefined {
  const t = norm(title)
  if (t === q) return 2
  if (t.startsWith(q)) return 3
  const tWords = words(t)
  if (tWords.some((w) => w.startsWith(q))) return 4
  if (qWords.length && qWords.every((qw) => tWords.some((w) => w.startsWith(qw)))) return 5
  if (t.includes(q)) return 6
  return undefined
}

/**
 * Title and key matches from the title index (FR-54): an exact issue key
 * first, then keys it starts, then titles, best first (the whole title, its
 * start, a word's start, every word, anywhere), shorter titles first.
 */
export function matchTitles(index: TitlesJSON | undefined, query: string, limit = TITLE_LIMIT): ItemRow[] {
  const q = norm(query)
  if (!index || !q) return []
  const qWords = words(q)
  const projects = new Map(index.projects.map((p) => [p.id, p.name]))
  const scored: { row: ItemRow; score: number }[] = []
  for (const i of index.issues) {
    const key = i.key.toLowerCase()
    const score = key === q ? 0 : q.length > 1 && key.startsWith(q) && /\d|-$/.test(q) ? 1 : titleScore(i.title, q, qWords)
    if (score !== undefined) scored.push({ score, row: { kind: 'issue', id: i.id, title: i.title, key: i.key, where: projects.get(i.projectId) ?? '' } })
  }
  for (const p of index.pages) {
    const score = titleScore(p.name, q, qWords)
    if (score !== undefined) scored.push({ score, row: { kind: 'page', id: p.id, title: p.name, where: p.path } })
  }
  scored.sort((a, b) => a.score - b.score || a.row.title.length - b.row.title.length || compareNames(a.row.title, b.row.title) || a.row.id.localeCompare(b.row.id))
  return scored.slice(0, limit).map((s) => s.row)
}

const ORDER = Object.keys(CATALOG)
const rank = (c: BoundCommand) => {
  const at = ORDER.indexOf(c.id)
  return at < 0 ? ORDER.length : at
}

/**
 * The palette's commands matching the query (every word starts a word of
 * the title), in the catalog's order, Anywhere first. One command bound by
 * two screens is offered once (the newest binding). Those that wait for a query, the screens of
 * Settings and the workspaces of other organizations, come last: they never take the place of what the open screen can do.
 */
export function matchCommands(bound: BoundCommand[], query: string): BoundCommand[] {
  const qWords = words(norm(query))
  const seen = new Set<string>()
  const out: BoundCommand[] = []
  for (const c of bound) {
    if (!c.def.palette || (c.def.whenTyped && !qWords.length) || seen.has(c.id)) continue
    seen.add(c.id)
    const tWords = words(norm(c.title))
    if (qWords.every((qw) => tWords.some((w) => w.startsWith(qw)))) out.push(c)
  }
  return out.sort((a, b) => Number(!!a.def.whenTyped) - Number(!!b.def.whenTyped) || GROUPS.indexOf(a.group) - GROUPS.indexOf(b.group) || rank(a) - rank(b) || a.title.localeCompare(b.title))
}

/** The key cap a command shows in the palette: its first single key, or its chord. */
export function commandKey(c: BoundCommand): string | undefined {
  const def = c.id in CATALOG ? CATALOG[c.id as CommandId] : undefined
  return def && 'keys' in def ? def.keys[0] : def && 'chord' in def ? def.chord : undefined
}
