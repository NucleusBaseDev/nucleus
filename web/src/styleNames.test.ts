// @vitest-environment node
import { posix } from 'node:path'
import { parseSync } from 'vite'
import { expect, it } from 'vitest'

// The class names of the CSS Modules and the code agree:
//
// - styles.x names a class of its module. Without one it is undefined: the
//   element loses its style, and neither the type check nor the build says so.
// - Every class and every keyframes of a module is used.
//
// A name must be readable here: styles.x, styles['x'], or a condition between
// such strings as the key. Any other key is refused, and so is handing the whole
// module on. Where a value picks the class, write the choice out:
//
//   const tone = { ok: styles.ok, late: styles.spare }
//
// Test files are left out: classLookups.test.ts keeps class names out of them.

type Files = Record<string, string>
type Node = { type: string; start: number } & Record<string, unknown>
type Sheet = { classes: Map<string, number>; problems: string[] }

const MODULE = /\.module\.css$/
const isNode = (value: unknown): value is Node => !!value && typeof (value as Node).type === 'string'
const lineAt = (text: string, at: number) => text.slice(0, at).split('\n').length

/** The class names of one module, each with its line, and the keyframes that nothing there plays. */
function readSheet(file: string, css: string): Sheet {
  // Comments, strings and what :global() names become blanks, so the line numbers stay.
  const blank = (s: string) => s.replace(/[^\n]/g, ' ')
  const code = css.replace(/\/\*[\s\S]*?\*\/|"[^"\n]*"|'[^'\n]*'/g, blank).replace(/:global\((?:[^()]|\([^()]*\))*\)/g, blank)
  const classes = new Map<string, number>()
  for (const rule of code.matchAll(/([^{};]+)\{/g)) {
    if (rule[1].trim().startsWith('@')) continue
    for (const m of rule[1].matchAll(/\.(-?[_a-zA-Z][\w-]*)/g)) if (!classes.has(m[1])) classes.set(m[1], lineAt(code, rule.index + m.index))
  }
  const played = [...code.matchAll(/[\s;{]animation(?:-name)?\s*:([^;}]*)/g)].flatMap((m) => m[1].split(/[\s,]+/))
  const idle = [...code.matchAll(/@keyframes\s+([\w-]+)/g)].filter((m) => !played.includes(m[1]))
  return { classes, problems: idle.map((m) => `${file}:${lineAt(code, m.index)} no rule plays @keyframes ${m[1]}: remove it`) }
}

/** The names a key can be, or undefined when only running the code would tell. */
function namesOf(key: unknown): string[] | undefined {
  if (!isNode(key)) return undefined
  if (key.type === 'Literal' && typeof key.value === 'string') return [key.value]
  if (key.type !== 'ConditionalExpression') return undefined
  const [yes, no] = [namesOf(key.consequent), namesOf(key.alternate)]
  return yes && no && [...yes, ...no]
}

/** Reads one script: calls `use` for each class it names, and returns what can't be read. */
function readScript(file: string, code: string, use: (sheet: string, name: string, line: number) => void): string[] {
  const { program, errors } = parseSync(file, code)
  if (errors.length) throw new Error(`${file}: ${errors[0].message}`)
  const sheets = new Map<string, string>()
  const problems: string[] = []
  const refuse = (node: Node, why: string) => problems.push(`${file}:${lineAt(code, node.start)} ${why}`)
  const visit = (node: unknown): void => {
    if (Array.isArray(node)) return node.forEach(visit)
    if (!node || typeof node !== 'object') return
    if (isNode(node)) {
      const source = (node.source as { value?: unknown } | null | undefined)?.value
      if (typeof source === 'string' && MODULE.test(source)) {
        const [only, more] = (node.type === 'ImportDeclaration' ? node.specifiers : []) as Node[]
        if (!only || more || only.type !== 'ImportDefaultSpecifier') return void refuse(node, `import ${source} under one name: import styles from '…'`)
        return void sheets.set((only.local as { name: string }).name, posix.join(posix.dirname(file), source))
      }
      const sheet = node.type === 'MemberExpression' && isNode(node.object) && node.object.type === 'Identifier' ? sheets.get(node.object.name as string) : undefined
      if (sheet) {
        const names = node.computed ? namesOf(node.property) : [(node.property as { name: string }).name]
        if (names) names.forEach((name) => use(sheet, name, lineAt(code, node.start)))
        else refuse(node, `the key of ${code.slice(node.start, node.end as number)} is only known at run time: write the choice out, as { ok: styles.ok }`)
        return visit(node.computed ? node.property : null)
      }
      if (node.type === 'Identifier' && sheets.has(node.name as string)) refuse(node, `${node.name as string} is a whole module: name each class where it is used`)
      // A plain name after a dot, or before a colon in an object or a type, is no variable.
      if (node.type === 'MemberExpression' && !node.computed) return visit(node.object)
      if (node.key && !node.computed && !node.shorthand) return visit(Object.entries(node).filter(([k]) => k !== 'key').map(([, v]) => v))
    }
    Object.values(node).forEach(visit)
  }
  visit(program)
  return problems
}

/** Every class that is used but missing, or there but unused, and every use that can't be read. */
function disagreements(files: Files): string[] {
  const sheets = new Map(Object.entries(files).filter(([f]) => MODULE.test(f)).map(([f, css]) => [f, readSheet(f, css)]))
  const used = new Set<string>()
  const out = [...sheets.values()].flatMap((s) => s.problems)
  for (const [file, code] of Object.entries(files)) {
    if (!/\.tsx?$/.test(file) || /\.test\.tsx?$/.test(file)) continue
    out.push(...readScript(file, code, (sheet, name, line) => {
      used.add(`${sheet} ${name}`)
      if (!sheets.get(sheet)?.classes.has(name)) out.push(`${file}:${line} uses .${name}, which ${sheet} doesn't have`)
    }))
  }
  for (const [file, { classes }] of sheets) for (const [name, line] of classes) if (!used.has(`${file} ${name}`)) out.push(`${file}:${line} no code uses .${name}: remove it`)
  return out
}

const sources = Object.fromEntries(
  Object.entries(import.meta.glob('./**/*.{ts,tsx,css}', { query: '?raw', import: 'default', eager: true }) as Files).map(([path, code]) => [path.slice(2), code]),
)

it('uses every class of the CSS Modules, and no other', () => {
  // A broken scan would pass without reading anything.
  expect(sources['ui/button.module.css']).toMatch(/\.primaryButton \{/)
  expect(sources['features/meta/ItemMeta.tsx']).toContain('styles.itemMeta')
  expect(disagreements(sources)).toEqual([])
})

const check = (code: string, css = '.shown { gap: 0; }\n.spare { margin: 0; }') => disagreements({ 'ui/X.tsx': `import styles from './x.module.css'\n${code}`, 'ui/x.module.css': css })

it('names a class that is missing, and one that nothing uses', () => {
  expect(check('const a = [styles.shown, styles.raw]')).toEqual(["ui/X.tsx:2 uses .raw, which ui/x.module.css doesn't have", 'ui/x.module.css:2 no code uses .spare: remove it'])
  expect(disagreements({ 'ui/X.tsx': "import styles from './gone.module.css'\nstyles.shown" })).toEqual(["ui/X.tsx:2 uses .shown, which ui/gone.module.css doesn't have"])
  expect(disagreements({ 'ui/x.module.css': '.shown { gap: 0; }' })).toEqual(['ui/x.module.css:1 no code uses .shown: remove it'])
})

it.each([
  ['a string', "const a = [styles['shown'], styles['spare']]"],
  ['a condition', "const a = styles[late ? 'spare' : 'shown']"],
  ['an object that writes the choice out', 'const tone = { ok: styles.shown, late: styles.spare }[state]'],
  ['the same word as a property', 'let a: { styles: string }\na = { styles: [styles.shown, styles.spare], b: other.styles }'],
])('reads %s', (_, code) => {
  expect(check(code)).toEqual([])
})

it.each([
  ['a key known only at run time', 'const a = styles[tone]', 'ui/X.tsx:2 the key of styles[tone] is only known at run time'],
  ['a template', 'const a = styles[`${tone}Row`]', 'ui/X.tsx:2 the key of styles[`${tone}Row`] is only known at run time'],
  ['a whole module passed on', 'draw(styles)', 'ui/X.tsx:2 styles is a whole module'],
  ['a module taken apart', 'const { shown } = styles', 'ui/X.tsx:2 styles is a whole module'],
  ['named imports', "import { shown } from './x.module.css'", 'ui/X.tsx:2 import ./x.module.css under one name'],
  ['a module loaded later', "import('./x.module.css')", 'ui/X.tsx:2 import ./x.module.css under one name'],
])('refuses %s', (_, code, what) => {
  expect(check(`${code}; [styles.shown, styles.spare]`)).toEqual([expect.stringContaining(what)])
})

it('reads selectors only, and leaves out what :global() names', () => {
  const css = `/* .old */
@media (width >= 37.5em) { .shown:not(.spare) :global(.theirs:not(.other)) > p { background: url("a.png"); margin: .5em; } }`
  expect(check('const a = [styles.shown, styles.spare]', css)).toEqual([])
  expect(check('const a = styles.shown', css)).toEqual(['ui/x.module.css:2 no code uses .spare: remove it'])
})

it('names keyframes that nothing plays', () => {
  const css = '.shown { animation: 1s ease in; }\n.spare { animation-name: in, out; }\n@keyframes in { to { top: 0; } }\n@keyframes out { to { top: 0; } }\n@keyframes gone { to { top: 0; } }'
  expect(check('const a = [styles.shown, styles.spare]', css)).toEqual(['ui/x.module.css:5 no rule plays @keyframes gone: remove it'])
})
