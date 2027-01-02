import { useLayoutEffect, useRef, useState, type RefObject } from 'react'
import type { StatusCategory } from '../../data/client'
import { settingsErrorCopy, type TemplateStatus } from '../../data/settings'
import { Button } from '../../ui/Button'
import { useKeepFocus } from '../../ui/focus'
import { Select } from '../../ui/Select'
import { StatusIcon } from '../../ui/StatusIcon'
import { EditList, type ListActions, type ListEntry } from './EditList'
import { NewEntry } from './NewEntry'
import { KIND_NAME, KINDS, statusStays } from './statusKinds'
import { useSaves } from './useSaves'
import editableRow from './editableRow.module.css'

/** One entry of a list for new projects: a status with its kind, or an issue type. */
type Item = { name: string; category?: StatusCategory }
type KeyedItem = Item & { key: string }

const MAX = 30

/** Statuses stand by kind, as in a project. Issue types keep their places. */
const inOrder = <T extends Item>(items: T[]): T[] =>
  items.some((i) => i.category) ? KINDS.flatMap((k) => items.filter((i) => i.category === k.value)) : items

/**
 * Gives the saved entries keys. They have none of their own, so one keeps the
 * key of the entry with its name, else of the one that stood in its place.
 */
function keyed(items: Item[], before: KeyedItem[]): KeyedItem[] {
  const taken = new Set<string>()
  const names = new Set(items.map((i) => i.name))
  return inOrder(items).map((item, i) => {
    const was = before.find((b) => b.name === item.name) ?? (before[i] && !names.has(before[i].name) ? before[i] : undefined)
    let key = was?.key ?? item.name
    while (taken.has(key)) key += '+'
    taken.add(key)
    return { ...item, key }
  })
}

const unkeyed = (items: KeyedItem[]): Item[] => items.map(({ name, category }) => (category ? { name, category } : { name }))

/** The list as it is saved, and how to change it: each change is saved at once. */
function useTemplate(value: Item[], onSave: (value: Item[]) => Promise<unknown>) {
  const { busy, save } = useSaves(settingsErrorCopy)
  const [items, setItems] = useState(() => keyed(value, []))
  const [seen, setSeen] = useState(JSON.stringify(value))
  if (JSON.stringify(value) !== seen) {
    setSeen(JSON.stringify(value))
    setItems(keyed(value, items))
  }
  // A change builds on the one saved before it, also before this renders again.
  const latest = useRef(items)
  useLayoutEffect(() => {
    latest.current = items
  })
  const change = (edit: (items: KeyedItem[]) => KeyedItem[], done?: string) =>
    save(async () => {
      const next = inOrder(edit(latest.current))
      await onSave(unkeyed(next))
      latest.current = next
      setItems(next)
    }, done)
  return { items, busy, change }
}

/** Why the last ones stay. */
const stays = (item: Item, items: Item[]) =>
  item.category ? statusStays({ category: item.category }, items as TemplateStatus[]) : items.length === 1 ? 'The only issue type' : undefined

/**
 * The statuses or issue types that new projects start with. A list that comes
 * from above is only read, until "Change for …" makes it the level's own.
 */
export function TemplateList({ statuses, value, own, changeFor, busy: outerBusy, labelledBy, describedBy, next, onSave, onOwn }: {
  /** A list of statuses, and not of issue types. */
  statuses: boolean
  value: Item[]
  /** The level has a list of its own, and the user may change it. */
  own: boolean
  /** The level by name, when the user may give it a list of its own. */
  changeFor?: string
  busy: boolean
  labelledBy: string
  describedBy: string
  /** Takes the focus when the button goes away. */
  next: RefObject<HTMLElement | null>
  onSave: (value: Item[]) => Promise<unknown>
  onOwn: () => void
}) {
  const noun = statuses ? 'status' : 'issue type'
  const { items, busy, change } = useTemplate(value, onSave)
  const [kind, setKind] = useState<StatusCategory>('started')
  const button = useRef<HTMLButtonElement>(null)
  const firstStarted = items.findIndex((i) => i.category === 'started')
  const entries = items.map((item, i): ListEntry => ({
    key: item.key,
    name: item.name,
    group: item.category,
    kind: item.category && KIND_NAME[item.category],
    mark: item.category && <StatusIcon category={item.category} shape={item.category === 'started' && i > firstStarted ? 'later' : undefined} label={null} />,
    stays: stays(item, items),
  }))
  const nameOf = (key: string) => items.find((i) => i.key === key)?.name ?? ''
  const patch = (key: string, to: Partial<Item>, done: string) => change((all) => all.map((i) => (i.key === key ? { ...i, ...to } : i)), done)
  const actions: ListActions = {
    onRename: (key, name) => patch(key, { name }, `Renamed ${nameOf(key)} to ${name}`),
    onRemove: (key) => change((all) => all.filter((i) => i.key !== key), `Removed ${nameOf(key)}`),
    onOrder: (keys) => change((all) => [...all].sort((a, b) => keys.indexOf(a.key) - keys.indexOf(b.key))),
    kinds: !statuses ? undefined : {
      options: KINDS,
      onChange: (key, category) => {
        const item = items.find((i) => i.key === key)
        // The list keeps a Done status, so issues can be closed.
        const lastDone = item?.category === 'done' && items.filter((i) => i.category === 'done').length === 1
        if (lastDone && category !== 'done') return Promise.resolve('A project needs at least one Done status.')
        return patch(key, { category: category as StatusCategory }, `${nameOf(key)} is now ${KIND_NAME[category as StatusCategory]}`)
      },
    },
  }
  const names = items.map((i) => i.name)
  return (
    <div role="group" aria-labelledby={labelledBy} aria-describedby={describedBy} data-testid={statuses ? 'status-template' : 'type-template'}>
      <EditList noun={noun} labelledBy={labelledBy} entries={entries} actions={own ? actions : undefined} busy={busy} next={button} rowTestId="template-row" />
      {own && (
        <NewEntry noun={noun} others={names} button={button} busy={busy} testId={statuses ? 'status' : 'type'} full={items.length < MAX ? undefined : `A list has up to ${MAX}.`}
          onAdd={(name) => change((all) => [...all, { key: `new ${name}`, name, ...(statuses && { category: kind }) }], `Added ${name}`)}>
          {statuses && <Select className={editableRow.categorySelect} value={kind} aria-label="New status kind" onChange={setKind} options={KINDS} />}
        </NewEntry>
      )}
      {!own && changeFor && <ChangeFor level={changeFor} busy={outerBusy} next={next} onChange={onOwn} />}
    </div>
  )
}

/** Makes an inherited list the level's own: the one way to change it here. */
function ChangeFor({ level, busy, next, onChange }: { level: string; busy: boolean; next: RefObject<HTMLElement | null>; onChange: () => void }) {
  const button = useRef<HTMLButtonElement>(null)
  useKeepFocus(button, next)
  return (
    <Button ref={button} className={editableRow.newButton} busy={busy} busyLabel="Saving…" onClick={onChange} data-testid="template-own">
      Change for {level}
    </Button>
  )
}
