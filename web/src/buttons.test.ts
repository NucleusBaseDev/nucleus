// @vitest-environment node
import { posix } from 'node:path'
import { parseSync } from 'vite'
import { expect, it } from 'vitest'

// A button's look is in web/src/ui once: four kinds in two sizes, and the icon
// button (DESIGN.md, Buttons). This reads the whole app and names:
//
// - a button that isn't a Button, an IconButton or a Segmented: a raw
//   <button>, or a Radix trigger or close button without asChild;
// - a class that gives one of them more than a place, and a rule of a feature
//   that styles every button inside something;
// - a use of ui/button.module.css itself: a link takes buttonLook() instead;
// - a button with a field's outline, and a field with a button's fill.
//
// Test files and stories are left out.

type Files = Record<string, string>
type Node = { type: string; start: number; end: number } & Record<string, unknown>

type Allowed = { why: string; of: string[]; outline?: boolean }[]

/**
 * What has the element of a button and a look of its own (DESIGN.md, "Not a
 * button to the eye"). Each entry names a file and the classes of the element,
 * or a sheet and its class. One that no longer matches fails too. `outline`: it
 * stands for a field, so it may have a field's outline.
 */
const ALLOWED: Allowed = [
  {
    why: 'a row of a list or a menu, which is a button from edge to edge',
    of: [
      'editor/ActionMenu.tsx actionItem',
      'features/history/HistoryPanel.tsx versionRow',
      'features/issues/PhoneFilters.tsx menuItem menuButton',
      'features/issues/board/BoardColumn.tsx strip fold',
      'features/kb/MoveDialog.tsx choiceRow',
      'features/kb/TemplatePicker.tsx choiceRow',
      'features/kb/WorkspaceMenu.tsx contextRow',
      'features/kb/rail/PhoneAccount.tsx menuItem menuButton',
      'ui/AccountAppearance.tsx menuItem menuButton',
      'ui/GroupHeader.tsx toggle',
    ],
  },
  {
    why: 'the arrow and name that fold what is below them',
    of: [
      'editor/nodes/ToggleView.tsx toggleChevron',
      'features/issues/ProjectList.tsx railToggle',
      'features/issues/RowNesting.tsx toggle',
      'features/issues/check/CheckDescription.tsx foldToggle',
      'features/issues/Timeline.tsx run',
      'features/issues/issue/Attributes.tsx chip fold',
      'features/kb/rail/KnowledgeHead.tsx railToggle',
    ],
  },
  { why: 'a tab of the phone', of: ['features/issues/board/BoardTabs.tsx tab', 'features/kb/PhoneNavigation.tsx (no class)'] },
  { why: 'a chip that says what is chosen', of: ['editor/nodes/CodeBlockView.tsx languagePill', 'ui/FilterChip.tsx chip'] },
  { why: 'the name of an issue or page in its header, which goes back to the top', of: ['ui/ItemName.tsx name'] },
  { why: 'a name of the path to the open settings level', of: ['features/settings/LevelPicker.tsx step'] },
  { why: 'the value of an issue, which opens its picker', of: ['features/issues/issue/AttributeFields.tsx (no class)'] },
  { why: 'the empty text of an issue, which starts editing', of: ['features/issues/issue/IssueDescription.tsx invite'], outline: true },
  { why: 'a switch', of: ['ui/Switch.tsx switch'] },
  { why: 'a field that opens its list or its calendar', of: ['ui/DatePicker.tsx fieldInput fieldButton', 'ui/Select.tsx fieldInput fieldButton'], outline: true },
  { why: 'the status icon of a row, which opens the statuses', of: ['ui/IssueLine.tsx button'] },
  { why: 'a picture: the avatar, and Play on a video', of: ['editor/nodes/VideoEmbedView.tsx videoPlay', 'features/kb/rail/AvatarMenu.tsx userAvatar', 'ui/AccountAppearance.tsx userAvatar'] },
  { why: 'the handle of a block, a table row, a column or a row of a list', of: ['editor/ActionMenu.tsx (no class)', 'editor/BlockHandle.tsx grip', 'editor/nodes/TableView.tsx cellButton', 'features/settings/EditList.tsx handle'] },
  { why: 'the formatting toolbar', of: ['editor/Toolbar.tsx toolbarButton textButton', 'editor/Toolbar.tsx toolbarButton'] },
  { why: 'a main button with a size or a motion of its own: sign in, and New issue over the phone tabs', of: ['features/auth/Login.module.css submitButton', 'features/kb/PhoneNavigation.module.css newIssue'] },
  { why: 'its look comes from whoever uses it, and is checked there', of: ['ui/PickerMenu.tsx (no class)'] },
]

/** What a class may say about a button: where it stands, how wide it is and when it shows. */
const PLACE = /^(align-self|bottom|flex(-.+)?|grid-(area|column|row)|inset(-.+)?|justify-(content|self)|left|margin(-.+)?|max-width|min-width|opacity|order|overflow|pointer-events|position|right|text-overflow|top|visibility|width|z-index|--hit-[xy]|display|transition)$/

const OWN = new Set(['ui/Button.tsx', 'ui/Segmented.tsx', 'ui/buttonLook.ts'])
const LOOKS = new Set(['buttonLook', 'iconButtonLook'])
const RADIX = /^(AlertDialog|Dialog|DropdownMenu|Popover)\.(Trigger|Close|Cancel|Action)$/
const isNode = (value: unknown): value is Node => !!value && typeof (value as Node).type === 'string'

/** Every class a node names, as `sheet class`. */
function classesIn(code: string, sheets: Map<string, string>): string[] {
  return [...code.matchAll(/\b(\w+)\.(\w+)/g)].filter((m) => sheets.has(m[1])).map((m) => `${sheets.get(m[1])} ${m[2]}`)
}

/** The raw buttons of one file, by their classes, and the classes its real buttons get. */
function readScript(file: string, code: string) {
  const { program, errors } = parseSync(file, code)
  if (errors.length) throw new Error(`${file}: ${errors[0].message}`)
  const sheets = new Map<string, string>()
  const raw: { key: string; line: number; classes: string[] }[] = []
  const places = new Set<string>()
  const fields = new Set<string>()
  const text = (node: unknown) => (isNode(node) ? code.slice(node.start, node.end) : '')
  const keyOf = (classes: string[]) => `${file} ${classes.map((c) => c.split(' ')[1]).join(' ') || '(no class)'}`
  const lineOf = (node: Node) => code.slice(0, node.start).split('\n').length
  const visit = (node: unknown): void => {
    if (Array.isArray(node)) return node.forEach(visit)
    if (!node || typeof node !== 'object') return
    if (isNode(node)) {
      if (node.type === 'ImportDeclaration') {
        const source = (node.source as { value: string }).value
        const [only] = node.specifiers as Node[]
        if (source.endsWith('.module.css') && only) sheets.set((only.local as { name: string }).name, posix.join(posix.dirname(file), source))
        return
      }
      if (node.type === 'JSXOpeningElement') {
        const tag = text(node.name)
        const attributes = node.attributes as Node[]
        const named = (name: string) => attributes.find((a) => text(a.name) === name)
        const own = text(named('className')?.value)
        const classes = classesIn(own, sheets)
        if (tag === 'Button' || tag === 'IconButton' || tag === 'Segmented') classes.forEach((c) => places.add(c))
        else if (tag === 'button' || (RADIX.test(tag) && !named('asChild')))
          raw.push({ key: keyOf(classes), line: lineOf(node), classes })
        else if (tag === 'input' || tag === 'select' || tag === 'textarea') classes.forEach((c) => fields.add(c))
      }
      // What a shared menu puts on its button.
      if (node.type === 'JSXAttribute' && text(node.name) === 'triggerProps' && /\bclassName:/.test(text(node.value)) && !/\bbuttonLook\(|\biconButtonLook\(/.test(text(node.value))) {
        const classes = classesIn(text(node.value), sheets)
        raw.push({ key: keyOf(classes), line: lineOf(node), classes })
      }
      // classes(buttonLook(), styles.x), wherever a link or a menu takes it.
      if (node.type === 'CallExpression' && text(node.callee) === 'classes' && (node.arguments as Node[]).some((a) => a.type === 'CallExpression' && LOOKS.has(text(a.callee))))
        classesIn(text(node), sheets).forEach((c) => places.add(c))
    }
    Object.values(node).forEach(visit)
  }
  visit(program)
  return { raw, places, fields }
}

/** The rules of a sheet: what each styles, with its declarations. Comments are left out. */
function rulesOf(css: string): { subject: string; selector: string; declarations: [string, string][] }[] {
  const plain = css.replace(/\/\*[\s\S]*?\*\//g, '')
  return [...plain.matchAll(/([^{};]+)\{([^{}]*)\}/g)].flatMap(([, selectors, body]) => {
    const declarations = body.split(';').map((d) => d.trim()).filter(Boolean).map((d): [string, string] => [d.slice(0, d.indexOf(':')).trim(), d.slice(d.indexOf(':') + 1).trim()])
    return selectors.split(/,(?![^(]*\))/).map((s) => {
      // What stands in :has() and :not() is not what the rule styles.
      const selector = s.trim()
      const bare = selector.replace(/:(has|not)\((?:[^()]|\([^()]*\))*\)/g, '')
      return { selector, subject: bare.split(/\s*[>+~]\s*|\s+(?![^(]*\))/).at(-1)!, declarations }
    })
  })
}

const names = (subject: string, name: string) => new RegExp(`\\.${name}(?![\\w-])`).test(subject)

function problems(files: Files, allowed: Allowed): string[] {
  const free = new Set(allowed.flatMap((a) => a.of))
  const fieldLike = new Set(allowed.filter((a) => a.outline).flatMap((a) => a.of))
  const used = new Set<string>()
  const out: string[] = []
  const places = new Set<string>()
  const fields = new Set<string>()
  const rawClasses = new Set<string>()
  for (const [file, code] of Object.entries(files)) {
    if (!/\.tsx?$/.test(file) || /\.(test|stories)\.tsx?$/.test(file) || OWN.has(file)) continue
    if (/button\.module\.css/.test(code)) out.push(`${file} uses ui/button.module.css: draw a Button, or give a link buttonLook()`)
    const script = readScript(file, code)
    for (const { key, line, classes } of script.raw) {
      if (!fieldLike.has(key)) classes.forEach((c) => rawClasses.add(c))
      if (free.has(key)) used.add(key)
      else out.push(`${file}:${line} draws its own button (${key.slice(file.length + 1)}): use Button, IconButton or Segmented from ui`)
    }
    script.places.forEach((c) => places.add(c))
    script.fields.forEach((c) => fields.add(c))
  }
  for (const c of places) {
    const [sheet, name] = c.split(' ')
    const look = rulesOf(files[sheet]).filter((r) => names(r.subject, name)).flatMap((r) => r.declarations.map(([property]) => property).filter((p) => !PLACE.test(p)))
    if (!look.length) continue
    if (free.has(`${sheet} ${name}`)) used.add(`${sheet} ${name}`)
    else out.push(`${sheet} .${name} gives a button a look (${[...new Set(look)].join(', ')}): a class may only place it`)
  }
  for (const [file, css] of Object.entries(files)) {
    if (!file.endsWith('.css') || file.startsWith('ui/')) continue
    for (const { subject, selector, declarations } of rulesOf(css)) {
      if (!/^button(?![\w.-])/.test(subject) || declarations.every(([p]) => PLACE.test(p))) continue
      out.push(`${file} "${selector}" styles the buttons inside: use the kinds and sizes of ui`)
    }
  }
  const has = (c: string, token: string) => {
    const [sheet, name] = c.split(' ')
    return rulesOf(files[sheet]).some((r) => names(r.subject, name) && r.declarations.some(([, value]) => value.includes(`var(${token})`)))
  }
  for (const c of rawClasses) if (has(c, '--control-border')) out.push(`${c}: only a field has this outline`)
  for (const c of fields) if (has(c, '--button-fill')) out.push(`${c}: only a button has this fill`)
  for (const entry of free) if (!used.has(entry)) out.push(`allowed but no longer there: ${entry}`)
  return out
}

const sources = Object.fromEntries(
  Object.entries(import.meta.glob('./**/*.{ts,tsx,css}', { query: '?raw', import: 'default', eager: true }) as Files).map(([path, code]) => [path.slice(2), code]),
)

it('draws every button in one of the four kinds', () => {
  // A broken scan would pass without reading anything.
  expect(sources['ui/button.module.css']).toContain('--button-primary-start')
  expect(sources['ui/Confirm.tsx']).toContain('<Button kind="delete"')
  expect(problems(sources, ALLOWED)).toEqual([])
})

it('keeps the outline to the fields and the fill to the buttons', () => {
  const button = sources['ui/button.module.css']
  expect(button).not.toContain('--control-border')
  expect(sources['ui/segmented.module.css']).not.toContain('--control-border')
  expect(sources['ui/field.module.css']).toContain('--control-border')
  expect(sources['ui/field.module.css']).not.toContain('--button-fill')
})

const check = (code: string, css = '', allowed: Allowed = []) =>
  problems({ 'features/x/X.tsx': `import styles from './X.module.css'\n${code}`, 'features/x/X.module.css': css }, allowed)

it.each([
  ['a raw button', '<button className={styles.go}>Go</button>', '', 'features/x/X.tsx:2 draws its own button (go)'],
  ['a raw button without a class', '<button>Go</button>', '', 'features/x/X.tsx:2 draws its own button ((no class))'],
  ['a Radix trigger that draws one', '<Dialog.Trigger className={styles.go}>Go</Dialog.Trigger>', '', 'features/x/X.tsx:2 draws its own button (go)'],
  ['a look on a Button', '<Button className={styles.go}>Go</Button>', '.box .go:hover { margin: 0; color: red; }', 'features/x/X.module.css .go gives a button a look (color)'],
  ['a look on a link', '<Link className={classes(buttonLook(), styles.go)} />', '.go { border: 0; }', 'features/x/X.module.css .go gives a button a look (border)'],
  ['a rule for the buttons inside', '', '.box > button { color: red; }', 'features/x/X.module.css ".box > button" styles the buttons inside'],
  ['a menu that draws its button', "<PickerMenu triggerProps={{ className: styles.go }} />", '', 'features/x/X.tsx:2 draws its own button (go)'],
  ['the sheet itself', "import button from '../../ui/button.module.css'", '', 'features/x/X.tsx uses ui/button.module.css'],
])('refuses %s', (_, code, css, what) => {
  expect(check(code, css)).toEqual([expect.stringContaining(what)])
})

it('allows a place for a button, and what stands inside or beside it', () => {
  const css = '@media (width < 600px) { .go { margin-left: auto; width: 100%; } }\n.go > svg { color: red; }\n.box:has(.go) { color: red; }'
  expect(check('<Button className={styles.go}><svg /></Button>', css)).toEqual([])
  expect(check('<Dialog.Close asChild><Button>Cancel</Button></Dialog.Close>')).toEqual([])
})

it('allows a listed button, without the outline of a field, and names an entry that is no longer needed', () => {
  const allowed = [{ why: 'a row', of: ['features/x/X.tsx go'] }]
  expect(check('<button className={styles.go} />', '.go { color: red; }', allowed)).toEqual([])
  expect(check('<button className={styles.go} />', '.go { border: 1px solid var(--control-border); }', allowed)).toEqual(['features/x/X.module.css go: only a field has this outline'])
  expect(check('<input className={styles.in} />', '.in { background: var(--button-fill); }')).toEqual(['features/x/X.module.css in: only a button has this fill'])
  expect(check('', '', allowed)).toEqual(['allowed but no longer there: features/x/X.tsx go'])
})
