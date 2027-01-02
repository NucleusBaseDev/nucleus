import { useId, useRef, useState, type KeyboardEvent, type PointerEvent, type ReactNode, type RefObject } from 'react'
import { announce } from '../../ui/announce'
import { classes } from '../../ui/classes'
import { useKeepFocus } from '../../ui/focus'
import { GripIcon } from '../../ui/icons'
import { MoreMenu, type MoreAction, type MoreChoice } from '../../ui/MoreMenu'
import { Switch } from '../../ui/Switch'
import { NameField } from './NameField'
import { useRowDrag, type RowDrag } from './useRowDrag'
import { useRowOrder } from './useRowOrder'
import dropLine from '../../ui/dropLine.module.css'
import field from '../../ui/field.module.css'
import srOnly from '../../ui/srOnly.module.css'
import styles from './EditList.module.css'

export type ListEntry = {
  key: string
  name: string
  /** The icon or dot before the name. */
  mark?: ReactNode
  /** Rows move inside their group only, which stands together in the list. */
  group?: string
  /** The group in words, after the name. */
  kind?: string
  /** Whether it waits for a person; undefined where nothing can. */
  waits?: boolean
  /** Why it can't be removed now. */
  stays?: string
}

/** What may be done to a list. Each answers why it was refused, or null. */
export type ListActions = {
  onRename: (key: string, name: string) => Promise<string | null>
  onRemove: (key: string) => Promise<string | null>
  /** Given where the order of the rows is the person's own. */
  onOrder?: (keys: string[]) => Promise<string | null>
  onWaits?: (key: string, waits: boolean) => Promise<string | null>
  /** Given where the kind of an entry can change. */
  kinds?: { options: MoreChoice['options']; onChange: (key: string, kind: string) => Promise<string | null> }
}

/**
 * The statuses, issue types or labels of a level (DESIGN Settings, Statuses
 * and types): one compact row each. Without `actions` it is only read. Rows
 * are dragged by their handle, moved with the arrow keys on it, or with Move
 * up and Move down in their menu.
 */
export function EditList({ noun, labelledBy, describedBy, entries, actions, removeLabel = 'Remove', busy = false, next, rowTestId }: {
  /** What an entry is, such as "status". */
  noun: string
  labelledBy: string
  describedBy?: string
  entries: ListEntry[]
  actions?: ListActions
  removeLabel?: string
  busy?: boolean
  /** Takes the focus of a row that goes away. */
  next?: RefObject<HTMLElement | null>
  rowTestId: string
}) {
  const list = useRef<HTMLUListElement>(null)
  const hintId = useId()
  const [refused, setRefused] = useState<{ key: string; why: string } | null>(null)
  const refuse = (key: string, why: string | null) => {
    setRefused(why === null ? null : { key, why })
    if (why !== null) announce(why, 'assertive')
  }
  const moved = useRef('')
  const { shown, put } = useRowOrder(
    entries.map((e) => e.key),
    (keys) => actions?.onOrder?.(keys) ?? Promise.resolve(null),
    (why) => refuse(moved.current, why),
  )
  const rows = shown.map((key) => entries.find((e) => e.key === key)!)

  /** Puts a row at a place among the others, and says where it is now. */
  const place = (key: string, index: number) => {
    const row = rows.find((r) => r.key === key)
    if (!row) return
    const order = shown.filter((k) => k !== key)
    order.splice(index, 0, key)
    if (order.join() === shown.join()) return
    moved.current = key
    setRefused(null)
    announce(`${row.name} moved to position ${index + 1} of ${order.length}`)
    void put(order)
  }
  const { drag, press } = useRowDrag(list, place)
  /** One step up or down, or nothing at the end of its group. */
  const step = (i: number, d: -1 | 1) => (rows[i + d] && rows[i + d].group === rows[i].group ? () => place(rows[i].key, i + d) : undefined)

  return (
    <div className={styles.frame}>
      {actions?.onWaits && <p className={styles.waitsHelp} data-testid="waits-help">The switch marks a {noun} that waits for a person.</p>}
      {actions?.onOrder && <span id={hintId} className={srOnly.srOnly}>Drag it, or press the up and down arrow keys.</span>}
      <ul ref={list} className={styles.list} aria-labelledby={labelledBy} aria-describedby={describedBy} data-readonly={actions ? undefined : ''}>
        {rows.map((row, i) => (
          <Row key={row.key} row={row} noun={noun} actions={actions} removeLabel={removeLabel} busy={busy} next={next} testId={rowTestId}
            others={rows.filter((r) => r !== row).map((r) => r.name)}
            up={step(i, -1)} down={step(i, 1)} endOf={row.kind}
            drag={drag?.key === row.key ? drag : undefined}
            line={dropSide(drag, rows, i)}
            onPress={(e) => press(e, row.key)} hintId={hintId}
            refused={refused?.key === row.key ? refused.why : null}
            onRefused={(why) => refuse(row.key, why)} />
        ))}
      </ul>
    </div>
  )
}

/** Where the drop line stands at this row: a row that would stay where it is shows none. */
function dropSide(drag: RowDrag | null, rows: ListEntry[], i: number): 'before' | 'after' | undefined {
  if (!drag) return undefined
  const from = rows.findIndex((r) => r.key === drag.key)
  if (drag.index === from) return undefined
  // Counted with the row still in its old place.
  if (drag.index < from) return i === drag.index ? 'before' : undefined
  return i === drag.index ? 'after' : undefined
}

function Row({ row, noun, actions, removeLabel, busy, next, testId, others, up, down, endOf, drag, line, onPress, hintId, refused, onRefused }: {
  row: ListEntry
  noun: string
  actions?: ListActions
  removeLabel: string
  busy: boolean
  next?: RefObject<HTMLElement | null>
  testId: string
  others: string[]
  up?: () => void
  down?: () => void
  /** The group it is first or last of, in words. */
  endOf?: string
  drag?: RowDrag
  line?: 'before' | 'after'
  onPress: (e: PointerEvent) => void
  hintId: string
  refused: string | null
  onRefused: (why: string | null) => void
}) {
  const more = useRef<HTMLButtonElement>(null)
  useKeepFocus(more, next)
  const { key, name } = row
  const say = (answer: Promise<string | null>) => void answer.then(onRefused)
  const arrows = (e: KeyboardEvent) => {
    const d = e.key === 'ArrowUp' ? -1 : e.key === 'ArrowDown' ? 1 : 0
    if (!d) return
    e.preventDefault()
    const move = d < 0 ? up : down
    if (move) move()
    else announce(`${name} is ${d < 0 ? 'first' : 'last'}${endOf ? ` of ${endOf}` : ''}`)
  }
  return (
    <li className={styles.row} data-testid={testId} data-row-key={key} data-group={row.group} data-dragging={drag ? '' : undefined}
      style={drag ? { transform: `translateY(${drag.dy}px)` } : undefined}>
      {line && <span className={classes(dropLine.line, styles.line)} data-side={line} data-testid="row-drop-line" aria-hidden="true" />}
      {actions?.onOrder && (
        <button type="button" className={styles.handle} aria-label={`Move ${name}`} aria-describedby={hintId} onPointerDown={onPress} onKeyDown={arrows} data-testid="row-handle">
          <GripIcon size={14} />
        </button>
      )}
      {row.mark && <span className={styles.mark}>{row.mark}</span>}
      {actions ? (
        <NameField value={name} label={`${capital(noun)} ${name} name`} others={others} onSave={(to) => actions.onRename(key, to)} />
      ) : (
        <span className={styles.name}>{name}</span>
      )}
      {row.kind && <span className={styles.kind}>{row.kind}</span>}
      {actions?.onWaits && row.waits !== undefined && (
        <Switch className={styles.waits} checked={row.waits} busy={busy} aria-label={`Waits for a person: ${name}`} onChange={(on) => say(actions.onWaits!(key, on))}>
          <span className={styles.waitsWords}>Waits for a person</span>
        </Switch>
      )}
      {actions?.onWaits && row.waits === undefined && <span className={styles.waits} />}
      {!actions && row.waits && <span className={styles.waitsText}>Waits for a person</span>}
      {actions && (
        <span className={styles.more}>
          <MoreMenu label={`Actions for ${name}`} testId="row-more" buttonRef={more}
            actions={rowActions(row, actions, removeLabel, up, down, say)}
            choice={actions.kinds && { label: 'Kind', value: row.group ?? '', options: actions.kinds.options, onChange: (kind) => say(actions.kinds!.onChange(key, kind)) }} />
        </span>
      )}
      {refused && <p className={classes(field.fieldError, styles.refused)} data-testid="row-error">{refused}</p>}
    </li>
  )
}

const nothing = () => undefined

function rowActions(row: ListEntry, actions: ListActions, removeLabel: string, up: (() => void) | undefined, down: (() => void) | undefined, say: (answer: Promise<string | null>) => void): MoreAction[] {
  const order: MoreAction[] = !actions.onOrder ? [] : [
    { label: 'Move up', run: up ?? nothing, reason: up ? undefined : 'First here', testId: 'row-up' },
    { label: 'Move down', run: down ?? nothing, reason: down ? undefined : 'Last here', testId: 'row-down' },
  ]
  return [...order, { label: removeLabel, run: () => say(actions.onRemove(row.key)), reason: row.stays, testId: 'row-remove' }]
}

const capital = (words: string) => words[0].toUpperCase() + words.slice(1)
