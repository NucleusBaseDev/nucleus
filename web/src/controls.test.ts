// @vitest-environment node
import { parseSync } from 'vite'
import { expect, it } from 'vitest'

// The browser draws its own drop-down, check box, radio, date, file, colour and
// range controls differently everywhere. The app has one of each in web/src/ui:
// Select, DatePicker, CheckBox, RadioGroup, FileButton (and Switch). This reads
// the whole app and names every other <select>, and every element whose type is
// one of theirs, on an <input> or on a component that passes it on, also when
// plain code makes it (createElement, `box.type = 'checkbox'`). Plain text inputs
// are fine. It can't see a type that only a variable or a spread holds. Test files
// and stories are left out.

type Files = Record<string, string>
type Node = { type: string; start: number; end: number } & Record<string, unknown>

const OWN = new Set(['ui/Select.tsx', 'ui/DatePicker.tsx', 'ui/CheckBox.tsx', 'ui/FileButton.tsx'])
const KINDS = new Set(['checkbox', 'radio', 'date', 'file', 'color', 'range'])

/** A file without any of these words has nothing to find, and parsing every file is slow. */
const MENTIONS = new RegExp(`<select|['"](select|${[...KINDS].join('|')})['"]`)

/** What FEN-297 still has to change, as `file control`. It only gets shorter: an entry no longer needed fails. */
const WAITING = [
  'editor/Editor.tsx file',
  'features/auth/Wizard.tsx radio',
  'features/issues/CustomAttributes.tsx date',
  'features/issues/CustomAttributes.tsx select',
  'features/issues/DuePicker.tsx date',
  'features/issues/useIssueTrash.tsx radio',
  'features/settings/AccessibilityScreen.tsx checkbox',
  'features/settings/Backup.tsx select',
  'features/settings/IssueAttributes.tsx select',
  'features/settings/LevelSettingsScreen.tsx select',
  'features/settings/MembersScreen.tsx select',
  'features/settings/ProjectCatalog.tsx radio',
  'features/settings/ProjectCatalog.tsx select',
  'features/settings/ThemeEditor.tsx checkbox',
  'features/settings/ThemeEditor.tsx color',
  'features/settings/ThemeEditor.tsx range',
  'features/settings/ThemeEditor.tsx select',
  'features/settings/UsersScreen.tsx checkbox',
  'ui/AccountAppearance.tsx radio',
]

/** What stays the browser's own, with its reason. An entry no longer needed fails too. */
const OWN_LOOK = ['editor/schema/taskItem.ts checkbox'] // A task in the text: the document draws it (editor/prose.css).

const isNode = (value: unknown): value is Node => !!value && typeof (value as Node).type === 'string'

/** Every fixed string in an expression: both sides of a condition count. */
function strings(node: unknown): string[] {
  if (Array.isArray(node)) return node.flatMap(strings)
  if (!node || typeof node !== 'object') return []
  if (isNode(node) && node.type === 'Literal') return typeof node.value === 'string' ? [node.value] : []
  return Object.values(node).flatMap(strings)
}

/** The browser's own controls in one file. */
function controls(file: string, code: string): { kind: string; line: number }[] {
  const { program, errors } = parseSync(file, code)
  if (errors.length) throw new Error(`${file}: ${errors[0].message}`)
  const found: { kind: string; line: number }[] = []
  const visit = (node: unknown): void => {
    if (Array.isArray(node)) return node.forEach(visit)
    if (!node || typeof node !== 'object') return
    if (isNode(node) && node.type === 'JSXOpeningElement') {
      const line = code.slice(0, node.start).split('\n').length
      if ((node.name as { name?: string }).name === 'select') found.push({ kind: 'select', line })
      for (const a of node.attributes as Node[]) {
        if ((a.name as { name?: string } | undefined)?.name !== 'type') continue
        for (const kind of strings(a.value)) if (KINDS.has(kind)) found.push({ kind, line })
      }
    }
    if (isNode(node)) {
      const line = code.slice(0, node.start).split('\n').length
      const member = node.type === 'AssignmentExpression' ? (node.left as Node) : undefined
      const called = node.type === 'CallExpression' ? (node.callee as Node) : undefined
      const name = called?.type === 'MemberExpression' ? (called.property as { name?: string }).name : (called as { name?: string } | undefined)?.name
      const args = (node.arguments ?? []) as Node[]
      if ((member?.property as { name?: string } | undefined)?.name === 'type') for (const kind of strings(node.right)) if (KINDS.has(kind)) found.push({ kind, line })
      if (name === 'createElement' && args[0]?.value === 'select') found.push({ kind: 'select', line })
      if ((name === 'createElement' && args[0]?.value === 'input') || (name === 'setAttribute' && args[0]?.value === 'type'))
        for (const kind of strings(args.slice(1))) if (KINDS.has(kind)) found.push({ kind, line })
    }
    Object.values(node).forEach(visit)
  }
  visit(program)
  return found
}

function problems(files: Files, waiting: string[]): string[] {
  const left = new Set(waiting)
  const out: string[] = []
  for (const [file, code] of Object.entries(files)) {
    if (/\.(test|stories|d)\.tsx?$/.test(file) || OWN.has(file) || !MENTIONS.test(code)) continue
    for (const { kind, line } of controls(file, code)) {
      left.delete(`${file} ${kind}`)
      if (!waiting.includes(`${file} ${kind}`)) out.push(`${file}:${line} draws the browser's own ${kind}: use the one in ui`)
    }
  }
  for (const entry of left) out.push(`no longer needed: ${entry}`)
  return out
}

const sources = Object.fromEntries(
  Object.entries(import.meta.glob(['./**/*.tsx', './**/*.ts'], { query: '?raw', import: 'default', eager: true }) as Files).map(([path, code]) => [path.slice(2), code]),
)

it("draws no browser's own control outside ui", () => {
  // A broken scan would pass without reading anything.
  expect(sources['ui/Select.tsx']).toContain('<select')
  expect(problems(sources, [...WAITING, ...OWN_LOOK])).toEqual([])
})

it.each([
  ['a select', '<select />', 'select'],
  ['a check box', '<input type="checkbox" />', 'checkbox'],
  ['one side of a condition', "<input type={a ? 'date' : 'text'} />", 'date'],
  ['a component that passes the type on', '<Field type="file" />', 'file'],
  ['one that plain code makes', "box.type = 'checkbox'", 'checkbox'],
  ['a type set as an attribute', "box.setAttribute('type', 'range')", 'range'],
  ['a created select', "document.createElement('select')", 'select'],
  ['a created input', "createElement('input', { type: 'date' })", 'date'],
])('refuses %s', (_, code, kind) => {
  expect(problems({ 'features/x/X.tsx': code }, [])).toEqual([`features/x/X.tsx:1 draws the browser's own ${kind}: use the one in ui`])
  expect(problems({ 'features/x/X.tsx': code }, [`features/x/X.tsx ${kind}`])).toEqual([])
})

it('allows fields to type in, and names an entry that is no longer needed', () => {
  expect(problems({ 'features/x/X.tsx': '<><input /><input type="password" /><button type="button" /></>' }, ['features/x/X.tsx select'])).toEqual(['no longer needed: features/x/X.tsx select'])
})
