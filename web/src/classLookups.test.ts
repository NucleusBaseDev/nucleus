// @vitest-environment node
import { parseSync } from 'vite'
import { expect, it } from 'vitest'

// No test finds an element by class name: class names belong to the
// style sheets, and a CSS Module renames them. Find an element by role, label,
// text or data-testid, and ask for a state through ARIA or a data attribute.
//
// This reads every file in web/e2e and every *.test.ts(x) in src, and names:
//
// - a class in any selector passed to locator(), querySelector(), closest(),
//   matches() and the like, or in a `selector` property;
// - a class the app uses, in any other string: that is how a selector reaches
//   a lookup through a variable, a parameter or a template;
// - a hyphenated class at the start of any other string ('.issue-row'), even if
//   the app no longer has it: a lookup that finds nothing proves nothing;
// - toHaveClass, getElementsByClassName, classList, className and the class
//   attribute.

type Allowed = { names: string[]; file?: string; why: string }

/**
 * Class names a test may use, because no other handle exists: third-party code
 * or a page that isn't the app's writes them. `file` keeps an entry to one
 * test file. A name that no test uses any more fails too.
 */
const ALLOWED: Allowed[] = [
  { names: ['ProseMirror-selectednode'], why: 'ProseMirror marks the selected node only with this class' },
  {
    names: ['svg-lockup', 'rail', 'login', 'card', 'pan', 'd', 'l', 'mk', 'wm'],
    file: '../e2e/smoke.spec.ts',
    why: 'the logo mock-up in _bmad-output, a fixed planning document: a page of its own, without the app or its styles',
  },
]

type Files = Record<string, string>
type App = { classes: Set<string>; tags: Set<string>; commands: Set<string> }
type Node = { type: string; start: number } & Record<string, unknown>

const LOOKUPS = new Set([
  'locator', 'frameLocator', 'waitForSelector', '$', '$$', '$eval', '$$eval',
  'querySelector', 'querySelectorAll', 'closest', 'matches', 'webkitMatchesSelector',
])
const CLASS_CALLS = new Set(['toHaveClass', 'toContainClass', 'getElementsByClassName'])
const ATTRIBUTE_CALLS = new Set(['getAttribute', 'hasAttribute', 'toHaveAttribute'])
const CLASS_PROPERTIES = new Set(['classList', 'className'])

/** A string that starts with a hyphenated class can only be a selector. */
const STALE = /^\.[a-z]+(-[a-z0-9]+)+(?![\w.-])/

const isNode = (value: unknown): value is Node => !!value && typeof (value as Node).type === 'string'

/** The class names in a selector: `.a`, `div.a`, `:has(.a)`, `[class~="a"]`. */
function classesIn(selector: string): string[] {
  const attributes = [...selector.matchAll(/\[\s*class\s*(?:[~|^$*]?=\s*["']?([^"'\]]*)["']?[^\]]*)?\]/g)].map((m) => m[1] ?? '[class]')
  // What stands in quotes or in another attribute is text, not a class.
  const plain = selector.replace(/\[[^\]]*\]/g, ' ').replace(/"[^"]*"|'[^']*'/g, ' ')
  return [...attributes, ...[...plain.matchAll(/\.(-?[_a-zA-Z][\w-]*)/g)].map((m) => m[1])]
}

/** The fixed text of a string or template. A placeholder reads as a space. */
function textOf(node: Node): string | undefined {
  if (node.type === 'Literal' && typeof node.value === 'string') return node.value
  if (node.type === 'TemplateLiteral') return (node.quasis as { value: { cooked: string } }[]).map((q) => q.value.cooked).join(' ')
  return undefined
}

const memberName = (node: unknown) => (isNode(node) && node.type === 'MemberExpression' ? nameOf(node.property) : undefined)
const nameOf = (node: unknown) => (isNode(node) ? ((node.name as string | undefined) ?? textOf(node)) : undefined)

/**
 * Every lookup by class in one file, as `file:line what`. `app` holds the
 * class names the app uses. `tags` (the elements it draws) and `commands`
 * keep a name such as `kb.page` or `nav.toggle` from reading as a selector.
 */
function lookups(file: string, code: string, { classes, tags, commands }: App, allowed: Allowed[] = [], used = new Set<string>()): string[] {
  const { program, errors } = parseSync(file, code)
  if (errors.length) throw new Error(`${file}: ${errors[0].message}`)
  const found = new Map<string, string>()
  const add = (node: Node, what: string) => found.set(`${node.start} ${what}`, `${file}:${code.slice(0, node.start).split('\n').length} ${what}`)
  const free = new Set(allowed.filter((a) => !a.file || a.file === file).flatMap((a) => a.names))
  const isFree = (name: string) => free.has(name) && !!used.add(name)
  /** Reads one string; `all` also refuses a class the app doesn't know. */
  const string = (node: Node, all: boolean): void => {
    const text = textOf(node)
    if (text === undefined) return
    const word = /^([\w-]+)(\.[\w-]+)+$/.exec(text)
    if (!all && word && (!tags.has(word[1]) || commands.has(text))) return
    // An address or a path: it starts with a slash or a scheme, or is one word with a slash.
    if (!all && /^\s*(\w+:\/)?\/|^\S*\/\S*$/.test(text)) return
    const refused = (name: string) => all || classes.has(name) || name === '[class]' || (STALE.test(text) && name.includes('-'))
    for (const name of classesIn(text)) if (refused(name) && !isFree(name)) add(node, `.${name}`)
  }
  const visit = (node: unknown): void => {
    if (Array.isArray(node)) return node.forEach(visit)
    if (!node || typeof node !== 'object') return
    if (isNode(node)) {
      // A module path is no selector.
      if (/^(Import|Export)\w*Declaration$/.test(node.type) && node.source) return visit(node.declaration)
      string(node, false)
      if (node.type === 'CallExpression') {
        const name = memberName(node.callee) ?? nameOf(node.callee) ?? ''
        const args = node.arguments as Node[]
        if (LOOKUPS.has(name)) everyString(args, (n) => string(n, true))
        if (ATTRIBUTE_CALLS.has(name) && args[0] && textOf(args[0]) === 'class') add(node, `${name}('class')`)
        if (CLASS_CALLS.has(name)) {
          const names = (code.slice(args[0]?.start, args.at(-1)?.end as number).match(/-?[_a-zA-Z][\w-]*/g) ?? []) as string[]
          if (!names.length || !names.every(isFree)) add(node, name)
        }
      }
      if (node.type === 'Property' && nameOf(node.key) === 'selector') everyString(node.value, (n) => string(n, true))
      const property = memberName(node)
      if (property && CLASS_PROPERTIES.has(property)) add(node, property)
    }
    Object.values(node).forEach(visit)
  }
  visit(program)
  return [...found.values()]
}

/** Calls `read` for every string below these nodes, but not inside a function passed along. */
function everyString(node: unknown, read: (node: Node) => void): void {
  if (Array.isArray(node)) return node.forEach((n) => everyString(n, read))
  if (!node || typeof node !== 'object' || (isNode(node) && /Function/.test(node.type))) return
  if (isNode(node) && textOf(node) !== undefined) read(node)
  // An option such as { hasText: 'file.txt' } is text; { has: … } is a lookup of its own.
  if (isNode(node) && node.type === 'ObjectExpression') return
  Object.values(node).forEach((n) => everyString(n, read))
}

const load = (files: unknown) => files as Files
const tests = load({
  ...import.meta.glob('../e2e/**/*.ts', { query: '?raw', import: 'default', eager: true }),
  ...import.meta.glob('./**/*.test.{ts,tsx}', { query: '?raw', import: 'default', eager: true }),
})
const styles = load(import.meta.glob('./**/*.css', { query: '?raw', import: 'default', eager: true }))
const code = load(import.meta.glob(['./**/*.{ts,tsx}', '!./**/*.test.{ts,tsx}'], { query: '?raw', import: 'default', eager: true }))

/** The class names of the style sheets and of className="…" in the app, the elements it draws and its commands. */
function readApp(): App {
  const names = Object.values(styles).flatMap((css) => classesIn(css.replace(/\/\*[\s\S]*?\*\//g, '').replace(/\{[^{}]*\}/g, ' ')))
  const written = Object.values(code).flatMap((tsx) => [...tsx.matchAll(/className(?:=|: )["']([^"']+)["']/g)].flatMap((m) => m[1].split(/\s+/)))
  const tags = Object.values(code).flatMap((tsx) => [...tsx.matchAll(/<([a-z][a-z0-9]*)[\s>/]/g)].map((m) => m[1]))
  return { classes: new Set([...names, ...written]), tags: new Set(tags), commands: new Set([...code['./ui/commands/catalog.ts'].matchAll(/'([\w-]+\.[\w-]+)'/g)].map((m) => m[1])) }
}

it('finds no element by class name', () => {
  const app = readApp()
  // A broken scan would pass without reading anything.
  expect(app.classes).toContain('srOnly')
  expect(app.tags).toContain('nav')
  expect(app.commands).toContain('nav.toggle')
  expect(tests['../e2e/board.spec.ts']).toContain('getByTestId')
  expect(tests['./ui/Logo.test.tsx']).toContain('Lockup')
  const used = new Set<string>()
  // This file holds the examples below.
  const found = Object.entries(tests).flatMap(([file, text]) => (file === './classLookups.test.ts' ? [] : lookups(file, text, app, ALLOWED, used)))
  expect(found, 'find it by role, label, text or data-testid instead').toEqual([])
  expect(ALLOWED.flatMap((a) => a.names).filter((name) => !used.has(name)), 'allowed but no longer used: remove it').toEqual([])
})

const app: App = { classes: new Set(['row', 'rail', 'toggle']), tags: new Set(['div', 'nav']), commands: new Set(['nav.toggle']) }
const check = (code: string, allowed?: Allowed[]) => lookups('x.spec.ts', code, app, allowed)

it.each([
  ['locator', "page.locator('.other')", '.other'],
  ['locator with an element', "page.locator('div > a.other')", '.other'],
  ['locator with a template', 'page.locator(`${tag} .other`)', '.other'],
  ['locator with a choice', "page.locator(phone ? '.other' : 'main')", '.other'],
  [':has()', "page.locator('label:has(.other)')", '.other'],
  ['hasNot', "page.locator('li', { has: page.locator('.other') })", '.other'],
  ['the class attribute', "page.locator('[class*=\"other\"]')", '.other'],
  ['querySelector', "document.querySelector('.other')", '.other'],
  ['querySelector with a type', "document.querySelector<HTMLElement>('.other')!", '.other'],
  ['querySelectorAll', "[...body.querySelectorAll('.other p')]", '.other'],
  ['closest', "el.closest('.other')", '.other'],
  ['closest inside evaluate', "page.evaluate(() => document.activeElement!.closest('.other'))", '.other'],
  ['matches', "el.matches('.other')", '.other'],
  ['a CDP selector', "cdp.send('DOM.querySelectorAll', { nodeId, selector: '.other input' })", '.other'],
  ['a variable', "const wrap = '.row'\nawait size(wrap)", '.row'],
  ['a variable with an element', "const wrap = 'nav.rail'", '.rail'],
  ['a parameter', "await at(folder, '.row')", '.row'],
  ['a variable picked by a condition', "const wrap = phone ? '.row' : 'main'", '.row'],
  ['a template in a variable', 'const wrap = `[data-id="${id}"] .row`', '.row'],
  ['a variable with a class the app no longer has', "const row = '.old-row'\nawait none(row)", '.old-row'],
  ['toHaveClass', "expect(row).toHaveClass('other')", 'toHaveClass'],
  ['toHaveClass with a pattern', 'expect(row).toHaveClass(/other/)', 'toHaveClass'],
  ['toContainClass', "expect(row).toContainClass('other')", 'toContainClass'],
  ['getElementsByClassName', "document.getElementsByClassName('other')", 'getElementsByClassName'],
  ['classList', "el.classList.contains('other')", 'classList'],
  ['className', "expect(el.className).toBe('other')", 'className'],
  ['the attribute read', "el.getAttribute('class')", "getAttribute('class')"],
  ['the attribute expected', "expect(row).toHaveAttribute('class', /other/)", "toHaveAttribute('class')"],
])('names a lookup by %s', (_, code, what) => {
  expect(check(`\n${code}`)).toHaveLength(1)
  expect(check(`\n${code}`)[0]).toMatch(/^x\.spec\.ts:[23] /)
  expect(check(`\n${code}`)[0].split(' ').slice(1).join(' ')).toBe(what)
})

it.each([
  ['a test id', "page.getByTestId('row')\npage.locator('[data-testid=\"row\"]')"],
  ['an element, an id and an attribute', "page.locator('main > #content[data-open] input:focus')"],
  ['a dot inside an attribute', "page.locator('a[href$=\".row\"]')"],
  ['text beside a selector', "page.locator('li', { hasText: 'notes.row' })"],
  ['a command name', "run('rail.toggle')\nrun('nav.toggle')"],
  ['a file name and a module path', "import './x.row'\nupload('notes.txt')"],
  ['an address and a path', "open('https://example.test/report.row')\nopen(`/files/${id}/notes.row`)"],
  ['pasted HTML and a rendered component', "paste('<p class=\"row\">')\nrender(<div className=\"row\" />)"],
])('allows %s', (_, code) => {
  expect(lookups('x.test.tsx', code, app)).toEqual([])
})

it('allows a listed name, in its own file only', () => {
  const code = "page.locator('.theirs')\nexpect(rule).toHaveClass(/theirs/)"
  expect(check(code, [{ names: ['theirs'], why: 'theirs' }])).toEqual([])
  expect(check(code, [{ names: ['theirs'], file: 'x.spec.ts', why: 'theirs' }])).toEqual([])
  expect(check(code, [{ names: ['theirs'], file: 'y.spec.ts', why: 'theirs' }])).toHaveLength(2)
})
