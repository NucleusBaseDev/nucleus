// @vitest-environment node
import { posix } from 'node:path'
import { parseSync } from 'vite'
import { expect, it } from 'vitest'
import { dependencies } from '../package.json'

// The folder boundaries of the web app:
//
// - ui, data, editor and any other shared folder import no feature.
// - A feature imports from another feature only what its index.ts exports.
// - No file in data imports itself through others (a cycle).
// - The app imports a package only when package.json has it in dependencies: the
//   licence notices of the binary leave devDependencies out.
//
// Every way to name a module counts: import, import type, import('…') in code
// and in types, export … from, and @import and composes … from in a style
// sheet. import.meta.glob can reach any folder, so it is refused. The files directly
// in src (main.tsx, App.tsx, router.tsx, sheets.ts) put the app together, so they may
// import any file. Test files are left out: they render features to test shared
// code, and vi.mock needs the path of the file it replaces.

/**
 * Violations that need a larger refactor first, as `file -> import` with the
 * reason. The list only gets shorter: an entry that matches nothing fails too.
 */
const KNOWN: Record<string, string> = {}

type Files = Record<string, string>
type Import = { line: number; name: string | undefined }

const TEST = /\.test\.tsx?$/

/** The modules a script names; `name` is undefined when it is only known at run time. */
function scriptImports(file: string, code: string): Import[] {
  const { program, errors } = parseSync(file, code)
  if (errors.length) throw new Error(`${file}: ${errors[0].message}`)
  const found: Import[] = []
  const add = (start: number | undefined, name: string | undefined) => found.push({ line: code.slice(0, start).split('\n').length, name })
  const visit = (node: unknown) => {
    if (Array.isArray(node)) return node.forEach(visit)
    if (!node || typeof node !== 'object') return
    const { type, start, source } = node as { type?: string; start?: number; source?: { value?: unknown } | null }
    if (type === 'CallExpression' && code.startsWith('import.meta.glob', start)) add(start, undefined)
    if (type && source && /^(Import|Export|TSImport)/.test(type)) {
      const name = typeof source.value === 'string' ? source.value : undefined
      add(start, name)
    }
    Object.values(node).forEach(visit)
  }
  visit(program)
  return found
}

function styleImports(css: string): Import[] {
  // Comments become blanks, so the line numbers stay.
  const code = css.replace(/\/\*[\s\S]*?\*\//g, (c) => c.replace(/[^\n]/g, ' '))
  const names = [/@import\s+(?:url\(\s*)?['"]?([^'")\s;]+)/g, /\bcomposes\s*:[^;}]*?\sfrom\s+['"]([^'"]+)/g]
  return names.flatMap((name) => [...code.matchAll(name)]).map((m) => ({ line: code.slice(0, m.index).split('\n').length, name: m[1] }))
}

const featureOf = (path: string) => /^features\/([^/]+)/.exec(path)?.[1]

/** What is wrong with importing `name` from `file`, if anything. Paths are relative to src. */
function problem(file: string, name: string | undefined): string | undefined {
  if (name === undefined) return 'a module path must be a plain string, so this check can read it'
  if (!/^[./]/.test(name)) return undefined
  // Vite reads a leading / from the web folder, and a path may leave src and come back.
  const path = name.startsWith('/') ? posix.join('/web', name) : posix.resolve('/web/src', posix.dirname(file), name)
  const target = posix.relative('/web/src', path)
  if (!/^features(\/|$)/.test(target)) return undefined
  // A file directly in features belongs to no feature: it counts as shared.
  const from = /^features\/[^/]+\//.test(file) ? featureOf(file) : undefined
  if (!from) return `${file.split('/')[0]} is shared code and imports no feature`
  const to = featureOf(target)
  if (to === from || /^features\/[^/]+(\/(index(\.ts)?)?)?$/.test(target)) return undefined
  return `import it from features/${to}, whose index.ts exports what other features may use`
}

/** Every import that crosses a boundary and isn't known, and every known one that is gone. */
function violations(files: Files, known: Record<string, string>): string[] {
  const out: string[] = []
  const unused = new Set(Object.keys(known))
  for (const [file, code] of Object.entries(files)) {
    if (!file.includes('/') || TEST.test(file)) continue
    for (const { line, name } of file.endsWith('.css') ? styleImports(code) : scriptImports(file, code)) {
      const why = problem(file, name)
      if (!why) continue
      const key = `${file} -> ${name}`
      if (key in known) unused.delete(key)
      else out.push(`${file}:${line} imports ${name ?? 'a computed path'}: ${why}`)
    }
  }
  return [...out, ...[...unused].map((key) => `KNOWN lists "${key}", which is gone: remove the entry`)]
}

const sources = Object.fromEntries(
  Object.entries(import.meta.glob('./**/*.{ts,tsx,js,css}', { query: '?raw', import: 'default', eager: true }) as Files).map(([path, code]) => [path.slice(2), code]),
)

it('keeps every import inside the folder boundaries', () => {
  // A broken scan would pass without reading anything.
  expect(sources['features/kb/PageScreen.tsx']).toContain("from '../history'")
  expect(sources['ui/shared.css']).toContain('.dialog')
  expect(violations(sources, KNOWN)).toEqual([])
})

/** The file in `files` that `file` means by `name`, if it is one. */
function resolved(files: Files, file: string, name: string): string | undefined {
  if (!name.startsWith('.')) return undefined
  const path = posix.join(posix.dirname(file), name)
  return [path, `${path}.ts`, `${path}.tsx`, `${path}/index.ts`].find((p) => p in files)
}

/**
 * Every cycle among the files of one folder, as `a -> b -> a` from its first
 * file by name. Type imports count: they vanish from the built app, but two
 * files that need each other's types can't be read or changed on their own.
 */
function cycles(files: Files, folder: string): string[] {
  const names = Object.keys(files).filter((f) => f.startsWith(`${folder}/`) && /\.tsx?$/.test(f) && !TEST.test(f)).sort()
  const imports = new Map(names.map((f) => [f, new Set(scriptImports(f, files[f]).flatMap(({ name }) => (name && resolved(files, f, name)) || []))]))
  const found = new Set<string>()
  // The shortest way back to each file is enough to name what to cut.
  for (const start of names) {
    const from = new Map<string, string>()
    const queue = [start]
    for (const file of queue) {
      for (const next of imports.get(file) ?? []) {
        if (next === start) {
          const loop = [file]
          while (loop[0] !== start) loop.unshift(from.get(loop[0])!)
          const first = loop.indexOf([...loop].sort()[0])
          const turned = [...loop.slice(first), ...loop.slice(0, first)]
          found.add([...turned, turned[0]].join(' -> '))
          queue.length = 0
          break
        }
        if (!from.has(next)) {
          from.set(next, file)
          queue.push(next)
        }
      }
    }
  }
  return [...found]
}

it('keeps the data layer free of import cycles', () => {
  // A broken scan would pass without following anything.
  expect(resolved(sources, 'data/kb.ts', './queue')).toBe('data/queue.ts')
  expect(cycles(sources, 'data')).toEqual([])
})

it('names each cycle once, through values and types', () => {
  const files = {
    'data/a.ts': "import { b } from './b'",
    'data/b.ts': "import type { C } from './c'",
    'data/c.ts': "export * from './a'\nimport { d } from './d'",
    'data/d.ts': "import { e } from '../ui/e'\nimport { z } from 'uuid'",
    'data/a.test.ts': "import './d'",
    'ui/e.ts': "import { d } from '../data/d'",
  }
  expect(cycles(files, 'data')).toEqual(['data/a.ts -> data/b.ts -> data/c.ts -> data/a.ts'])
  expect(cycles({ ...files, 'data/d.ts': "import { c } from './c'" }, 'data')).toEqual(['data/a.ts -> data/b.ts -> data/c.ts -> data/a.ts', 'data/c.ts -> data/d.ts -> data/c.ts'])
  expect(cycles({ ...files, 'data/c.ts': '' }, 'data')).toEqual([])
})

const check = (file: string, code: string, known = {}) => violations({ [file]: code }, known)

it.each([
  ['an import', "import { A } from '../features/kb/A'"],
  ['a type import', "import type { A } from '../features/kb/A'"],
  ['a side effect', "import '../features/kb/A'"],
  ['a re-export', "export { A } from '../features/kb/A'"],
  ['a re-export of everything', "export * from '../features/kb/A'"],
  ['a dynamic import', "const a = () => import('../features/kb/A')"],
  ['a type of an import', "let a: import('../features/kb/A').A"],
])('names %s of a feature from shared code', (_, code) => {
  for (const folder of ['ui', 'data', 'editor'])
    expect(check(`${folder}/X.tsx`, `\n${code}\n`)).toEqual([`${folder}/X.tsx:2 imports ../features/kb/A: ${folder} is shared code and imports no feature`])
})

it('checks the stories of shared code too', () => {
  expect(sources['ui/Confirm.stories.tsx']).toContain("from './Confirm'")
  expect(check('ui/X.stories.tsx', "import { A } from '../features/kb'")).toHaveLength(1)
})

it('refuses even the index of a feature in shared code, and in folders it does not know', () => {
  expect(check('ui/X.tsx', "import { A } from '../features/kb'")).toHaveLength(1)
  expect(check('editor/nodes/X.tsx', "import { A } from '../../features/kb'")).toHaveLength(1)
  expect(check('lib/x.ts', "import { A } from '../features/kb'")).toHaveLength(1)
  expect(check('features/x.ts', "import { A } from './kb'")).toHaveLength(1)
})

it('follows a path from the web folder, and one that leaves src and comes back', () => {
  expect(check('ui/X.tsx', "import '/src/features/kb/kb.css'")).toHaveLength(1)
  expect(check('ui/x.css', "@import '/src/features/kb/kb.css';")).toHaveLength(1)
  expect(check('ui/X.tsx', "import { A } from '../../src/features/kb/A'")).toHaveLength(1)
  expect(check('features/issues/X.tsx', "import { A } from '/src/features/kb/A'")).toHaveLength(1)
  expect(check('features/issues/X.tsx', "import { A } from '/src/features/kb'\nimport { B } from '/src/ui/B'")).toEqual([])
})

it('reads composes in a CSS Module', () => {
  expect(check('ui/x.module.css', ".a {\n  composes: b c from '../features/kb/kb.module.css';\n}")).toEqual([
    'ui/x.module.css:2 imports ../features/kb/kb.module.css: ui is shared code and imports no feature',
  ])
  expect(check('ui/x.module.css', '.a { composes: b; }')).toEqual([])
})

it('names an import of another feature’s file', () => {
  const why = 'import it from features/kb, whose index.ts exports what other features may use'
  expect(check('features/issues/X.tsx', "import { A } from '../kb/A'")).toEqual([`features/issues/X.tsx:1 imports ../kb/A: ${why}`])
  expect(check('features/issues/X.tsx', "import '../kb/kb.css'")).toEqual([`features/issues/X.tsx:1 imports ../kb/kb.css: ${why}`])
  expect(check('features/issues/x.css', "/* one\n two */\n@import '../kb/kb.css';")).toEqual([`features/issues/x.css:3 imports ../kb/kb.css: ${why}`])
})

it('refuses a path it cannot read', () => {
  expect(check('ui/x.ts', 'const a = (n: string) => import(n)')).toEqual(['ui/x.ts:1 imports a computed path: a module path must be a plain string, so this check can read it'])
  expect(check('ui/x.ts', "const all = import.meta.glob('../**/*.ts')")).toHaveLength(1)
})

it.each([
  ['another feature’s index', 'features/issues/X.tsx', "import { A } from '../kb'\nexport { B } from '../kb/index'"],
  ['its own files', 'features/issues/parts/X.tsx', "import { A } from '../A'\nimport './x.css'"],
  ['shared code', 'features/issues/X.tsx', "import { A } from '../../ui/A'\nimport { useState } from 'react'"],
  ['shared code from shared code', 'ui/X.tsx', "import { a } from '../data/a'"],
  ['any file from the app’s entry files', 'router.tsx', "import { A } from './features/kb/A'"],
  ['any file from a test', 'ui/X.test.tsx', "import { A } from '../features/kb/A'"],
  ['words that only look like an import', 'ui/X.tsx', "// import '../features/kb/A'\nconst s = \"import '../features/kb/A'\""],
])('allows %s', (_, file, code) => {
  expect(check(file, code)).toEqual([])
})

it('accepts a known violation, and fails once it is gone', () => {
  const known = { 'ui/X.tsx -> ../features/kb/A': 'moves with FEN-0' }
  expect(check('ui/X.tsx', "import { A } from '../features/kb/A'", known)).toEqual([])
  expect(check('ui/X.tsx', "import { A } from './A'", known)).toEqual(['KNOWN lists "ui/X.tsx -> ../features/kb/A", which is gone: remove the entry'])
})

const packageOf = (name: string) => name.split('/', name.startsWith('@') ? 2 : 1).join('/')

/** Every package the app imports that isn't one of `allowed`. Tests and stories aren't in the app. */
function undeclared(files: Files, allowed: string[]): string[] {
  return Object.entries(files)
    .filter(([file]) => !TEST.test(file) && !/\.stories\.tsx?$/.test(file))
    .flatMap(([file, code]) => (file.endsWith('.css') ? styleImports(code) : scriptImports(file, code)).map((i) => ({ file, ...i })))
    .filter(({ name }) => name && !/^[./]/.test(name) && !allowed.includes(packageOf(name)))
    .map(({ file, line, name }) => `${file}:${line} imports ${name}: add ${packageOf(name!)} to dependencies in package.json, then run dev licences`)
}

it('imports only packages from dependencies, whose licences ship with the app', () => {
  expect(undeclared(sources, Object.keys(dependencies))).toEqual([])
})

it('names a package that is not in dependencies', () => {
  const files = {
    'ui/A.tsx': "import React from 'react'\nimport { x } from '@scope/tool/sub'\nimport './a.css'",
    'ui/a.css': "@import 'tool/a.css';",
    'ui/A.test.tsx': "import 'tool'",
    'ui/A.stories.tsx': "import 'tool'",
  }
  expect(undeclared(files, ['react'])).toEqual([
    'ui/A.tsx:2 imports @scope/tool/sub: add @scope/tool to dependencies in package.json, then run dev licences',
    'ui/a.css:1 imports tool/a.css: add tool to dependencies in package.json, then run dev licences',
  ])
})
