import { describe, expect, it } from 'vitest'
import type { FieldChange } from './api.gen'
import { changeLines, entryWords, feedWords, historyWords, sentence, type Change, type Said } from './changeWords'
import { formatFullDate } from '../ui/dates'

const text = (t: string) => ({ text: t })
const change = (field: string, from: string | null, to: string | null): FieldChange => ({ field, from: from === null ? null : text(from), to: to === null ? null : text(to) })
const entry = (...changes: FieldChange[]): Change => ({ action: 'update', command: 'x.Y', changedFields: changes.map((c) => c.field), changes })
const old = (command: string, ...changedFields: string[]): Change => ({ action: 'update', command, changedFields })
/** As Activity writes it, with X for the item. */
const feed = ({ verb, prep, rest }: Said) => [verb, prep, 'X', rest].filter(Boolean).join(' ')

describe('the words for a change', () => {
  it.each<[FieldChange, string, string]>([
    [change('status', 'In progress', 'Review'), 'moved it from In progress to Review', 'moved X from In progress to Review'],
    [change('priority', 'medium', 'high'), 'raised the priority from Medium to High', 'raised the priority of X from Medium to High'],
    [change('priority', 'urgent', 'low'), 'lowered the priority from Urgent to Low', 'lowered the priority of X from Urgent to Low'],
    [change('priority', 'none', 'high'), 'set the priority to High', 'set the priority of X to High'],
    [change('priority', 'low', 'none'), 'removed the priority (was Low)', 'removed the priority of X (was Low)'],
    [change('type', 'Bug', 'Feature'), 'changed the type from Bug to Feature', 'changed the type of X from Bug to Feature'],
    [change('assignee', null, 'ana'), 'assigned it to ana', 'assigned X to ana'],
    [change('assignee', 'ana', 'ben'), 'reassigned it from ana to ben', 'reassigned X from ana to ben'],
    [change('assignee', 'ana', null), 'removed the assignee (was ana)', 'removed the assignee of X (was ana)'],
    [change('dueDate', null, '2026-12-31'), `set the due date to ${formatFullDate('2026-12-31')}`, `set the due date of X to ${formatFullDate('2026-12-31')}`],
    [change('title', 'Wide board', 'Use the full width'), 'renamed it from “Wide board”', 'renamed X from “Wide board”'],
    [change('name', '2026-12-31', 'Notes'), 'renamed it from “2026-12-31”', 'renamed X from “2026-12-31”'],
    [change('folder', 'Home', 'Specs'), 'moved it from Home to Specs', 'moved X from Home to Specs'],
    [change('custom:Team', null, 'Web'), 'set Team to Web', 'set Team of X to Web'],
    [change('custom:Team', 'Web', 'Server'), 'changed Team from Web to Server', 'changed Team of X from Web to Server'],
    [change('custom:Team', 'Web', null), 'removed Team (was Web)', 'removed Team of X (was Web)'],
    [{ field: 'parent', from: null, to: { text: 'Shell', key: 'FEN-1', kind: 'issue' } }, 'set the parent to FEN-1', 'set the parent of X to FEN-1'],
    [{ field: 'parent', from: { text: '', kind: 'issue', withheld: true }, to: null }, 'removed the parent (was an issue you can’t open)', 'removed the parent of X (was an issue you can’t open)'],
    [{ field: 'folder', from: { text: '', kind: 'folder', withheld: true }, to: text('Specs') }, 'moved it from a folder you can’t open to Specs', 'moved X from a folder you can’t open to Specs'],
    [{ field: 'labels', from: null, to: null, added: ['Bug', 'Phone'] }, 'added the labels Bug and Phone', 'added the labels Bug and Phone to X'],
    [{ field: 'labels', from: null, to: null, removed: ['Bug'] }, 'removed the label Bug', 'removed the label Bug from X'],
  ])('%#: %s', (c, history, activity) => {
    const [line] = changeLines(entry(c))
    expect(sentence(line, 'the issue')).toBe(history)
    expect(feed(line)).toBe(activity)
  })

  it('keeps one line for a claimed issue that is done', () => {
    const done = entry(change('status', 'Review', 'Done'), change('claim', 'Claude Code, MACHINE-A', null))
    expect(historyWords([done])).toBe('moved it from Review to Done and released it')
  })

  it.each<[Change, string, string]>([
    [old('issues.SetStatus', 'status'), 'changed the status', 'changed the status of X'],
    [old('issues.SetAttribute', 'custom:Team'), 'changed the Team', 'changed the Team of X'],
    [old('issues.UpdateDescription', 'description'), 'changed the description', 'changed the description of X'],
    [old('issues.CheckCriteria', 'description'), 'changed the description', 'changed the description of X'],
    [old('issues.ClaimIssue', 'claim'), 'claimed the issue', 'claimed X'],
    [old('issues.ReleaseIssue', 'claim'), 'released the issue', 'released X'],
    [old('links.LinkIssues', 'links'), 'added a link', 'added a link to X'],
    [old('history.RestoreVersion', 'version'), 'restored a version', 'restored a version of X'],
    [{ action: 'create', command: 'issues.CreateIssue', changedFields: ['title'] }, 'created the issue', 'created X'],
    [{ action: 'trash', command: 'history.TrashItem', changedFields: [] }, 'moved it to the trash', 'moved X to the trash'],
    [{ ...old('kb.SetChoicesDone', 'choicesDone'), changes: [change('choicesDone', null, 'ana')] }, 'finished choosing', 'finished choosing on X'],
    [{ ...old('kb.SetChoicesDone', 'choicesDone'), changes: [change('choicesDone', 'ana', null)] }, 'reopened the choices', 'reopened the choices on X'],
  ])('without values: %#', (e, history, activity) => {
    expect(historyWords([e])).toBe(history)
    expect(feed(feedWords([e]))).toBe(activity)
  })

  it('shortens a long name, and has it whole for the opened line', () => {
    const long = 'Let the desktop board use the full width of the window '.repeat(3).trim()
    const e = entry(change('title', long, 'Short'))
    expect(historyWords([e])).toMatch(/^renamed it from “Let the .{25,35}…”$/)
    expect(sentence(changeLines(e, true)[0])).toBe(`renamed it from “${long}”`)
    const cut: FieldChange = { field: 'custom:Notes', from: null, to: { text: 'n'.repeat(500), cut: true } }
    expect(sentence(changeLines(entry(cut), true)[0])).toBe(`set Notes to ${'n'.repeat(500)}…`)
  })

  it('says every field that a restored version put back', () => {
    const e = { ...old('history.RestoreVersion', 'version'), changes: [change('title', 'New', 'Old'), change('priority', 'low', 'high')] }
    expect(changeLines(e).map((l) => sentence(l))).toEqual(['restored a version', 'renamed it from “New”', 'raised the priority from Low to High'])
    expect(historyWords([e])).toBe('restored a version')
  })
})

describe('ticked criteria', () => {
  const ticks = (from: number, to: number) => entry(change('criteria', String(from), String(to)))
  /** The text changed in the same save. */
  const withText = (from: number, to: number): Change => ({ ...ticks(from, to), changedFields: ['description', 'criteria'] })
  const text = old('issues.UpdateDescription', 'description')
  const status = entry(change('status', 'Todo', 'In progress'))
  const priority = entry(change('priority', 'low', 'medium'))

  it.each<[string, Change[], string, string]>([
    ['one', [ticks(0, 1)], 'ticked 1 criterion', 'ticked 1 criterion of X'],
    ['several', [ticks(2, 5)], 'ticked 3 criteria', 'ticked 3 criteria of X'],
    ['taken back', [ticks(1, 0)], 'unticked 1 criterion', 'unticked 1 criterion of X'],
    ['several taken back', [ticks(4, 2)], 'unticked 2 criteria', 'unticked 2 criteria of X'],
    ['with text', [withText(2, 3)], 'ticked 1 criterion and changed the description', 'ticked 1 criterion and changed the description of X'],
    ['in a row', [ticks(0, 1), ticks(1, 3)], 'ticked 3 criteria', 'ticked 3 criteria of X'],
    ['back to where they were', [ticks(1, 2), ticks(2, 1)], 'changed the criteria', 'changed the criteria of X'],
    ['among others, last', [ticks(0, 1), status, priority], 'changed the status, priority and 1 criterion', 'did 3 things to X'],
    ['the net number', [status, ticks(0, 3), ticks(3, 2)], 'changed the status and 2 criteria', 'did 3 things to X'],
    ['none in the end', [status, ticks(1, 2), ticks(2, 1)], 'changed the status', 'did 3 things to X'],
    ['and text', [withText(0, 1), text], 'changed the description and 1 criterion', 'did 3 things to X'],
    ['after a claim', [old('issues.ClaimIssue', 'claim'), ticks(0, 2)], 'claimed the issue and ticked 2 criteria', 'did 2 things to X'],
  ])('%s', (_, entries, history, activity) => {
    expect(historyWords(entries)).toBe(history)
    expect(feed(feedWords(entries))).toBe(activity)
  })

  it('has a line of its own for the text', () => {
    expect(changeLines(withText(0, 2)).map((l) => sentence(l))).toEqual(['ticked 2 criteria', 'changed the description'])
    expect(sentence(entryWords(withText(0, 2)))).toBe('ticked 2 criteria and changed the description')
  })
})

describe('one line for several changes', () => {
  const status = entry(change('status', 'Todo', 'In progress'))
  const priority = entry(change('priority', 'low', 'medium'))
  const text = old('kb.UpdatePageContent', 'content')

  it('names what changed in an issue', () => {
    expect(historyWords([status, priority])).toBe('changed the status and priority')
    expect(historyWords([status, old('issues.UpdateDescription', 'description'), priority])).toBe('changed the status, description and priority')
    expect(historyWords([status, status, status])).toBe('changed the status 3 times')
    expect(historyWords([{ action: 'create' }, old('issues.ClaimIssue', 'claim'), status])).toBe('created the issue, claimed it and changed the status')
  })

  it('counts them in Activity', () => {
    expect(feed(feedWords(Array.from({ length: 12 }, () => text)))).toBe('changed X 12 times')
    expect(feed(feedWords([status, status]))).toBe('changed the status of X 2 times')
    expect(feed(feedWords([status, priority, { action: 'trash' }]))).toBe('did 3 things to X')
  })

  it('does not count one change of two labels twice', () => {
    const both = entry({ field: 'labels', from: null, to: null, added: ['Bug'], removed: ['Phone'] })
    expect(historyWords([both])).toBe('changed the labels')
    expect(feed(feedWords([both]))).toBe('changed the labels of X')
  })
})
