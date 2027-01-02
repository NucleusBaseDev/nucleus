// What a change did, in words: one set for an issue's history, Activity and
// Today (FEN-327, FEN-306). A sentence has a place for the item, since each of
// them names it in its own way: "moved it from Todo to Done" in the issue
// itself, "moved FEN-12 from Todo to Done" in Activity.

import { formatFullDate, isDate } from '../ui/dates'
import { PRIORITIES, type FieldChange, type Priority } from './api.gen'
import { PRIORITY_NAME } from './client'

/** A change as the history, Activity and Today know it. `changes` is missing where no values were recorded. */
export type Change = { action?: string; command?: string; changedFields?: string[]; changes?: FieldChange[] }

/** What was done: the verb, then the item after its preposition (none when the verb acts on the item itself), then the rest. */
export type Said = {
  verb: string
  prep?: string
  rest?: string
  /** What it changed, for the one line of several changes: "status". Left out for what isn't a change of a field. */
  about?: string[]
  /** How many acceptance criteria it ticked; fewer than none for unticked ones. */
  ticked?: number
}

/** How many characters of a name or a text a line shows. */
const SHORT = 40

const FIELDS: Record<string, string> = {
  folder: 'location', dueDate: 'due date', choicesDone: 'choices', rank: 'place', types: 'issue types',
  custom: 'custom attributes', template: 'template setting',
}

/** A field as people read it. A custom attribute is named as written: "custom:Team" is "Team". */
const fieldName = (field: string) => (field.startsWith('custom:') ? field.slice('custom:'.length) : (FIELDS[field] ?? field))

/** "status", "status and priority", "status, priority and labels". */
const listOf = (words: string[]) => (words.length > 1 ? `${words.slice(0, -1).join(', ')} and ${words.at(-1)}` : (words[0] ?? ''))

/** Commands that say more than the fields they changed. */
const COMMANDS: Record<string, Said> = {
  'history.RestoreVersion': { verb: 'restored a version', prep: 'of' },
  'history.RestoreItem': { verb: 'restored', rest: 'from the trash' },
  'history.RestoreWorkspaceItem': { verb: 'restored', rest: 'from the trash' },
  'kb.MovePage': { verb: 'moved' },
  'kb.MoveFolder': { verb: 'moved' },
  'kb.RenamePage': { verb: 'renamed' },
  'kb.RenameFolder': { verb: 'renamed' },
  'issues.AddComment': { verb: 'commented', prep: 'on' },
  'issues.TrashComment': { verb: 'trashed a comment', prep: 'on' },
  'issues.RestoreComment': { verb: 'restored a comment', prep: 'on' },
  'issues.ClaimIssue': { verb: 'claimed' },
  'issues.ReleaseIssue': { verb: 'released' },
  'links.LinkIssues': { verb: 'added a link', prep: 'to' },
  'links.LinkIssuePage': { verb: 'added a link', prep: 'to' },
  'links.UnlinkIssues': { verb: 'removed a link', prep: 'from' },
  'links.UnlinkIssuePage': { verb: 'removed a link', prep: 'from' },
}

/** These have words of their own, whatever values came with them. */
const WHOLE = new Set(['issues.ClaimIssue', 'issues.ReleaseIssue'])

type Value = NonNullable<FieldChange['from']>

/** A text as far as the sentence shows it: whole when `full`, though a very long one was recorded only in part (`cut`). */
function shorten(text: string, cut: boolean | undefined, full: boolean): string {
  const letters = [...text]
  if (!full && letters.length > SHORT) return `${letters.slice(0, SHORT - 1).join('').trimEnd()}…`
  return cut ? `${text}…` : text
}

/** A value as the sentence shows it. */
function show(v: Value, full: boolean): string {
  // Its item is gone, or the reader may not open it.
  if (v.withheld) return v.kind === 'issue' ? 'an issue you can’t open' : `a ${v.kind || 'value'} you can’t open`
  if (v.key) return v.key
  return isDate(v.text) ? formatFullDate(v.text) : shorten(v.text, v.cut, full)
}

/** "set the due date to …", "changed the due date from … to …" or "removed the due date (was …)". */
function setting(what: string, about: string, from: string | undefined, to: string | undefined): Said {
  if (to === undefined) return { verb: `removed ${what}`, prep: 'of', rest: `(was ${from})`, about: [about] }
  if (from === undefined) return { verb: `set ${what}`, prep: 'of', rest: `to ${to}`, about: [about] }
  return { verb: `changed ${what}`, prep: 'of', rest: `from ${from} to ${to}`, about: [about] }
}

function priority(from: string, to: string): Said {
  const name = (p: string) => PRIORITY_NAME[p as Priority] ?? p
  const said = setting('the priority', 'priority', from === 'none' ? undefined : name(from), to === 'none' ? undefined : name(to))
  const [a, b] = [from, to].map((p) => PRIORITIES.indexOf(p as Priority))
  if (a < 1 || b < 1) return said
  return { ...said, verb: b > a ? 'raised the priority' : 'lowered the priority' }
}

function labels({ added = [], removed = [] }: FieldChange): Said[] {
  const some = (verb: string, prep: string, names: string[]): Said[] =>
    names.length ? [{ verb: `${verb} the ${names.length === 1 ? 'label' : 'labels'} ${listOf(names)}`, prep, about: ['labels'] }] : []
  return [...some('added', 'to', added), ...some('removed', 'from', removed)]
}

const criteria = (n: number) => `${n} ${n === 1 ? 'criterion' : 'criteria'}`

/** "ticked 1 criterion", "unticked 2 criteria"; "changed the criteria" when as many are ticked as before. */
function ticks(n: number): Said {
  const verb = n ? `${n > 0 ? 'ticked' : 'unticked'} ${criteria(Math.abs(n))}` : 'changed the criteria'
  return { verb, prep: 'of', about: ['criteria'], ticked: n }
}

/** The words for one recorded value. */
function valueWords(c: FieldChange, full: boolean): Said[] {
  if (c.added || c.removed) return labels(c)
  const { field, from, to } = c
  if (field === 'criteria') return [ticks(Number(to?.text ?? 0) - Number(from?.text ?? 0))]
  const about = [fieldName(field)]
  const [was, is] = [from, to].map((v) => v && show(v, full))
  if (!from && !to) return [{ verb: `changed the ${about[0]}`, prep: 'of', about }]
  if (field === 'priority') return [priority(from?.text ?? 'none', to?.text ?? 'none')]
  if ((field === 'title' || field === 'name') && from) return [{ verb: 'renamed', rest: `from “${shorten(from.text, from.cut, full)}”`, about }]
  if ((field === 'status' || field === 'folder') && from && to) return [{ verb: 'moved', rest: `from ${was} to ${is}`, about }]
  if (field === 'assignee' && to) return [{ verb: from ? 'reassigned' : 'assigned', rest: from ? `from ${was} to ${is}` : `to ${is}`, about }]
  return [setting(field.startsWith('custom:') ? about[0] : `the ${about[0]}`, about[0], was ?? undefined, is ?? undefined)]
}

function valuesWords(changes: FieldChange[], full: boolean): Said[] {
  // Moving a claimed issue to a done status ends the claim: one action, so one line.
  const ends = changes.some((c) => c.field === 'claim' && !c.to) && changes.some((c) => c.field === 'status' && c.from && c.to)
  return changes.flatMap((c) => {
    if (ends && c.field === 'claim') return []
    const said = valueWords(c, full)
    return ends && c.field === 'status' ? said.map((s) => ({ ...s, rest: `${s.rest} and released it` })) : said
  })
}

const changed = (about: string[]): Said => ({ verb: `changed the ${listOf(about)}`, prep: 'of', about })

/** Everything one entry did, a line for each. `full`: long names and texts are whole. */
export function changeLines(e: Change, full = false): Said[] {
  const changes = e.changes ?? []
  if (e.action === 'create') return [{ verb: 'created' }]
  if (e.action === 'trash') return [{ verb: 'moved', rest: 'to the trash' }]
  const choices = changes.find((c) => c.field === 'choicesDone')
  if (choices) return [{ verb: choices.to ? 'finished choosing' : 'reopened the choices', prep: 'on' }]
  const command = COMMANDS[e.command ?? '']
  if (WHOLE.has(e.command ?? '')) return [command]
  const values = valuesWords(changes, full)
  if (e.command === 'history.RestoreVersion') return [command, ...values]
  // The ticks are told by their number; what else changed in the text has no value.
  if (values.some((v) => v.ticked) && e.changedFields?.includes('description')) return [...values, changed(['description'])]
  if (values.length) return values
  if (command) return [command]
  const about = (e.changedFields ?? []).map(fieldName)
  return [about.length ? changed(about) : { verb: 'changed' }]
}

/** One entry in one line, for where nothing opens: "ticked 1 criterion and changed the description". */
export function entryWords(e: Change): Said {
  const lines = changeLines(e)
  return lines[0].ticked ? { verb: listOf(lines.map((l) => l.verb)), prep: 'of' } : lines[0]
}

/** The sentence where the item is at hand: "moved it from Todo to Done". `noun` stands for the item after a verb alone: "created the issue". */
export function sentence({ verb, prep, rest }: Said, noun = 'it'): string {
  return [verb, !prep && (rest ? 'it' : noun), rest].filter(Boolean).join(' ')
}

/** What the lines changed, each once, what else was done, and the criteria ticked in all. */
function parts(lines: Said[]) {
  return {
    about: [...new Set(lines.flatMap((l) => (l.ticked === undefined ? (l.about ?? []) : [])))],
    acts: lines.filter((l) => !l.about),
    ticked: lines.reduce((n, l) => n + (l.ticked ?? 0), 0),
  }
}

/** One line is enough: there is only one, or the entry says itself what it did. */
const isOne = (entries: Change[], lines: Said[]) => lines.length === 1 || (entries.length === 1 && (!lines[0].about || !!lines[0].ticked))

/** One line for several changes in an issue's history: "changed the status, priority and labels". Oldest first. */
export function historyWords(entries: Change[]): string {
  const lines = entries.flatMap((e) => changeLines(e))
  if (isOne(entries, lines)) return sentence(entryWords(entries[0]), 'the issue')
  const { about, acts, ticked } = parts(lines)
  if (!acts.length && !about.length) return sentence(ticks(ticked))
  const said = [...new Set(acts.map((a) => sentence(a)))]
  // The first one names the issue, the others say "it".
  if (said.length) said[0] = sentence(acts[0], 'the issue')
  // The number of criteria ends the list; alone it has a verb of its own.
  if (about.length) said.push(`changed the ${listOf(ticked ? [...about, criteria(Math.abs(ticked))] : about)}`)
  else if (ticked) said.push(sentence(ticks(ticked)))
  const times = entries.filter((e) => changeLines(e).some((l) => l.ticked === undefined)).length
  if (!ticked && !acts.length && about.length === 1 && times > 1) said[0] += ` ${times} times`
  return listOf(said)
}

/** The same in Activity: "changed Build order 12 times", "did 4 things to FEN-12". Oldest first. */
export function feedWords(entries: Change[]): Said {
  const lines = entries.flatMap((e) => changeLines(e))
  if (isOne(entries, lines)) return entryWords(entries[0])
  const { about, acts, ticked } = parts(lines)
  if (!acts.length && !about.length) return ticks(ticked)
  if (acts.length || about.length > 1 || lines.some((l) => l.ticked)) return { verb: `did ${lines.length} things`, prep: 'to' }
  const rest = entries.length > 1 ? `${entries.length} times` : undefined
  // The text is what a page is: "changed Build order", not "changed the content of Build order".
  return about[0] === 'content' ? { verb: 'changed', rest } : { verb: `changed the ${about[0]}`, prep: 'of', rest }
}
