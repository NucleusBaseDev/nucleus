// Fails when a component in src/ui has no story. `make lint` and `dev check`
// run it: node scripts/check-stories.ts, in web.
//
// A component is an exported function or class with a capitalised name in a
// .tsx file. Its stories are beside it: Confirm.tsx has Confirm.stories.tsx,
// which must import the component and use it.
import { globSync, readFileSync } from 'node:fs'
import { posix } from 'node:path'
import { parseSync } from 'vite'

/**
 * Components that draw nothing to look at, as `file component` with the
 * reason. An entry that is no longer needed fails too.
 */
const NO_STORY: Record<string, string> = {
  'src/ui/AccountAppearance.tsx SafeModeProvider': 'passes safe mode down, and draws only its children',
  'src/ui/Announcer.tsx Announcer': 'its live regions are for screen readers only',
  'src/ui/ThemeBinding.tsx ThemeBinding': 'sets tokens on the page, and draws nothing',
}

type Node = { type: string; start: number; [key: string]: unknown }
type Files = Record<string, string>

const isNode = (v: unknown): v is Node => typeof (v as Node | null)?.type === 'string'
const nameOf = (v: unknown) => (v as { name?: string } | null | undefined)?.name

function parse(file: string, code: string): Node[] {
  const { program, errors } = parseSync(file, code)
  if (errors.length) throw new Error(`${file}: ${errors[0].message}`)
  return program.body as unknown as Node[]
}

/** Whether what a name is given makes it a component. When in doubt it does: a story or an entry in NO_STORY settles it. */
function drawn(name: string, value: unknown): boolean {
  if (!isNode(value) || !/^[A-Z]/.test(name)) return false
  switch (value.type) {
    case 'TSAsExpression':
    case 'TSSatisfiesExpression':
    case 'ParenthesizedExpression':
      return drawn(name, value.expression)
    case 'FunctionDeclaration':
    case 'FunctionExpression':
    case 'ArrowFunctionExpression':
    case 'ClassDeclaration':
    case 'ClassExpression':
      return true
    case 'CallExpression': {
      const callee = value.callee as Node
      return /[a-z]/.test(name) && (nameOf(callee) ?? nameOf(callee.property)) !== 'createContext'
    }
    // An alias, such as Dialog.Root under another name.
    case 'Identifier':
    case 'MemberExpression':
      return /[a-z]/.test(name)
  }
  return false
}

/** The components a file exports, with the line each is on. */
function components(file: string, code: string): { name: string; line: number }[] {
  const body = parse(file, code)
  const values = new Map<string, Node>()
  const declare = (d: unknown) => {
    if (!isNode(d)) return []
    const names = d.type === 'VariableDeclaration' ? (d.declarations as Node[]).map((v) => [nameOf(v.id), v.init]) : [[nameOf(d.id), d]]
    return names.flatMap(([name, value]) => {
      if (typeof name !== 'string' || !isNode(value)) return []
      values.set(name, value)
      return [name]
    })
  }
  for (const s of body) declare(s.type.startsWith('Export') ? s.declaration : s)

  const found: { name: string; line: number }[] = []
  const add = (name: string, value: unknown, at: Node) => {
    if (drawn(name, value)) found.push({ name, line: code.slice(0, at.start).split('\n').length })
  }
  for (const s of body) {
    if (s.type === 'ExportDefaultDeclaration') {
      const d = s.declaration as Node
      const name = nameOf(d.type === 'Identifier' ? d : d.id)
      add('Default', name ? values.get(name) : d, s)
    } else if (s.type === 'ExportNamedDeclaration' && !s.source) {
      for (const name of declare(s.declaration)) add(name, values.get(name), s)
      for (const spec of (s.specifiers as Node[] | undefined) ?? []) add(nameOf(spec.exported) ?? '', values.get(nameOf(spec.local) ?? ''), spec)
    }
  }
  return found
}

/** The components of `./name` that a story file uses; '*' for all of them. */
function shown(file: string, code: string, name: string): Set<string> {
  const body = parse(file, code)
  const used = new Set<string>()
  let stories = 0
  const visit = (v: unknown): void => {
    if (Array.isArray(v)) return v.forEach(visit)
    if (!v || typeof v !== 'object') return
    // `Meta<typeof Card>` names a component without showing it: of a type
    // expression, only the value inside counts.
    if (isNode(v) && v.type.startsWith('TS')) return visit(v.expression)
    if (isNode(v) && /^(Identifier|JSXIdentifier)$/.test(v.type)) used.add(nameOf(v) ?? '')
    Object.values(v).forEach(visit)
  }
  const imports = new Map<string, string>()
  for (const s of body) {
    if (s.type !== 'ImportDeclaration') {
      if (s.type === 'ExportNamedDeclaration' && s.exportKind !== 'type') stories++
      visit(s)
    } else if (new RegExp(`^\\./${name}(\\.tsx)?$`).test((s.source as { value: string }).value)) {
      for (const spec of s.specifiers as Node[]) {
        const imported = spec.type === 'ImportNamespaceSpecifier' ? '*' : spec.type === 'ImportDefaultSpecifier' ? 'Default' : nameOf(spec.imported)
        imports.set(nameOf(spec.local) ?? '', imported === 'default' ? 'Default' : (imported ?? ''))
      }
    }
  }
  return new Set(stories ? [...imports].filter(([local]) => used.has(local)).map(([, imported]) => imported) : [])
}

/** What is wrong, as file:line messages. */
export function missingStories(files: Files, known: Record<string, string> = {}): string[] {
  const out: string[] = []
  const unused = new Set(Object.keys(known))
  for (const [file, code] of Object.entries(files)) {
    if (/\.(test|stories)\.tsx$/.test(file)) continue
    const beside = file.replace(/\.tsx$/, '.stories.tsx')
    const has = beside in files ? shown(beside, files[beside], posix.basename(file, '.tsx')) : new Set()
    for (const { name, line } of components(file, code)) {
      if (has.has(name) || has.has('*')) continue
      if (!unused.delete(`${file} ${name}`)) out.push(`${file}:${line}: ${name} has no story: show its states in ${beside}`)
    }
  }
  return [...out, ...[...unused].map((entry) => `scripts/check-stories.ts:1: NO_STORY lists "${entry}", which has a story now or is gone: remove the entry`)]
}

// Its test only imports it. Asking `import.meta.main` would check nothing on
// the first Node 24 versions, which don't have it.
if (!process.env.VITEST) {
  const paths = globSync('src/ui/**/*.tsx').map((p) => p.replaceAll('\\', '/')).sort()
  // A broken scan would pass without reading anything.
  if (!paths.includes('src/ui/icons.tsx')) throw new Error('src/ui/icons.tsx not found: run this in web')
  const problems = missingStories(Object.fromEntries(paths.map((p) => [p, readFileSync(p, 'utf8')])), NO_STORY)
  if (problems.length) {
    console.error(problems.join('\n'))
    process.exitCode = 1
  } else console.log('stories: every component in src/ui has one')
}
