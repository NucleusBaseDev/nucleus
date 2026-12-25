// @vitest-environment node
import { expect, it } from 'vitest'
import { missingStories } from './check-stories.ts'

const STORY = "import { Card } from './Card'\nexport default { component: Card }\nexport const Plain = {}"
const check = (code: string, story?: string, known = {}) =>
  missingStories({ 'src/ui/Card.tsx': code, ...(story !== undefined && { 'src/ui/Card.stories.tsx': story }) }, known)

it('names the file, the line and the component without a story', () => {
  expect(check('\nexport function Card() { return null }')).toEqual(['src/ui/Card.tsx:2: Card has no story: show its states in src/ui/Card.stories.tsx'])
  expect(check('export function Card() { return null }', STORY)).toEqual([])
})

it('names only the component that the story file leaves out', () => {
  expect(check('export const Card = () => null\nexport const Row = () => null', STORY)).toEqual([expect.stringContaining('Card.tsx:2: Row has no story')])
})

it.each([
  ['an arrow function', 'export const Card = () => null'],
  ['a class', 'export class Card {}'],
  ['memo', 'const Inner = () => null\nexport const Card = memo(Inner)'],
  ['React.forwardRef', 'export const Card = React.forwardRef(() => null)'],
  ['a typed value', 'export const Card = (() => null) as FC'],
  ['another component under a new name', 'export const Card = Dialog.Root'],
  ['an export at the end', 'function Card() { return null }\nexport { Card }'],
  ['a new name at the end', 'function Inner() { return null }\nexport { Inner as Card }'],
  ['a default export', 'export default function Card() { return null }'],
  ['a default export by name', 'function Card() { return null }\nexport default Card'],
  ['a nameless default export', 'export default () => null'],
])('knows %s as a component', (_, code) => {
  expect(check(code)).toHaveLength(1)
})

it.each([
  ['a hook', 'export function useCard() {}'],
  ['a constant', "export const CARD = 'card'\nexport const Cards = ['a']"],
  ['a context', 'export const CardContext = createContext(null)\nexport const Other = React.createContext(null)'],
  ['a type', 'export type Card = { a: string }\nexport interface Row { a: string }'],
  ['a component that stays inside', 'function Card() { return null }'],
])('needs no story for %s', (_, code) => {
  expect(check(code)).toEqual([])
})

it.each([
  ['only imports it', "import { Card } from './Card'\nexport const Plain = {}"],
  ['imports another file’s', "import { Card } from '../Card'\nexport const Plain = { render: () => <Card /> }"],
  ['names it only in a type', "import { Card } from './Card'\nexport default {} satisfies Meta<typeof Card>\nexport const Plain: StoryObj<typeof Card> = {}"],
  ['has no story yet', "import { Card } from './Card'\nexport default { component: Card }"],
])('refuses a story file that %s', (_, story) => {
  expect(check('export const Card = () => null', story)).toHaveLength(1)
})

it('takes a story file that shows the whole module, or a default export', () => {
  expect(check('export const Card = () => null\nexport const Row = () => null', "import * as all from './Card'\nexport default { component: all.Card }\nexport const All = { render: () => Object.keys(all) }")).toEqual([])
  expect(check('export default () => null', "import Card from './Card'\nexport default { component: Card }\nexport const Plain = { render: () => <Card /> }")).toEqual([])
})

it('takes a component used in a typed value', () => {
  expect(check('export const Card = () => null', "import { Card } from './Card'\nexport default { component: Card } satisfies Meta<typeof Card>\nexport const Plain = {}")).toEqual([])
})

it('refuses a component that has a story but no props table', () => {
  const code = 'export const Card = () => null\nexport const Row = () => null'
  const story = (meta: string) => `import { Card, Row } from './Card'\nconst meta = ${meta}\nexport default meta\nexport const Plain = { render: () => <><Card /><Row /></> }`
  const missing = (line: number, name: string) =>
    `src/ui/Card.tsx:${line}: ${name} has no props table: name it in component or subcomponents of the meta in src/ui/Card.stories.tsx`
  expect(check(code, story('{}'))).toEqual([missing(1, 'Card'), missing(2, 'Row')])
  expect(check(code, story('{ component: Card } satisfies Meta<typeof Card>'))).toEqual([missing(2, 'Row')])
  expect(check(code, story('{ component: Card, subcomponents: { Row } } satisfies Meta<typeof Card>'))).toEqual([])
})

it('reads folders, and leaves tests out', () => {
  expect(missingStories({ 'src/ui/commands/Key.tsx': 'export const Key = () => null', 'src/ui/Card.test.tsx': 'export const Card = () => null' })).toEqual([
    'src/ui/commands/Key.tsx:1: Key has no story: show its states in src/ui/commands/Key.stories.tsx',
  ])
})

it('accepts an exception, and fails once it is not needed', () => {
  const known = { 'src/ui/Card.tsx Card': 'draws nothing' }
  expect(check('export const Card = () => null', undefined, known)).toEqual([])
  const stale = ['scripts/check-stories.ts:1: NO_STORY lists "src/ui/Card.tsx Card", which has a story now or is gone: remove the entry']
  expect(check('export const Card = () => null', STORY, known)).toEqual(stale)
  expect(check('', undefined, known)).toEqual(stale)
})
