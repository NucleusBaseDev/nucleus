import { useRef } from 'react'
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { subscribeAnnouncer } from '../../ui/announce'
import { EditList, type ListActions, type ListEntry } from './EditList'
import { hasUnsaved } from './unsaved'

const entries: ListEntry[] = [
  { key: 'b', name: 'Backlog', group: 'backlog', kind: 'Backlog', waits: false },
  { key: 'p', name: 'In progress', group: 'started', kind: 'Started', waits: false },
  { key: 'r', name: 'Review', group: 'started', kind: 'Started', waits: false },
  { key: 'c', name: 'To check', group: 'started', kind: 'Started', waits: true },
  { key: 'd', name: 'Done', group: 'done', kind: 'Done', stays: 'The only Done status' },
]

let heard: string[]
let disconnect: () => void
beforeEach(() => {
  heard = []
  disconnect = subscribeAnnouncer((text) => heard.push(text))
})
afterEach(() => {
  cleanup()
  disconnect()
  vi.restoreAllMocks()
})

const ok = () => Promise.resolve(null)
function show(over: Partial<ListActions> = {}) {
  const actions = { onRename: vi.fn(ok), onRemove: vi.fn(ok), onOrder: vi.fn(ok), onWaits: vi.fn(ok), ...over }
  render(<><h2 id="t">Statuses</h2><EditList noun="status" labelledBy="t" entries={entries} actions={actions} rowTestId="row" /></>)
  return actions
}
const names = () => screen.getAllByRole('textbox').map((el) => (el as HTMLInputElement).value)
const handle = (name: string) => screen.getByRole('button', { name: `Move ${name}` })
const nameOf = (name: string) => screen.getByRole<HTMLInputElement>('textbox', { name: `Status ${name} name` })

it('moves a row with the arrow keys inside its kind, and says its new position', async () => {
  const { onOrder } = show()
  fireEvent.keyDown(handle('Review'), { key: 'ArrowDown' })
  expect(names()).toEqual(['Backlog', 'In progress', 'To check', 'Review', 'Done'])
  expect(heard).toEqual(['Review moved to position 4 of 5'])
  expect(onOrder).toHaveBeenCalledWith(['b', 'p', 'c', 'r', 'd'])
  fireEvent.keyDown(handle('Review'), { key: 'ArrowDown' })
  expect(heard.at(-1)).toBe('Review is last of Started')
  expect(onOrder).toHaveBeenCalledTimes(1)
})

it('saves moves made meanwhile together, after the one under way', async () => {
  let finish: (answer: null) => void = () => {}
  const onOrder = vi.fn(() => new Promise<null>((resolve) => { finish = resolve }))
  show({ onOrder })
  fireEvent.keyDown(handle('To check'), { key: 'ArrowUp' })
  fireEvent.keyDown(handle('To check'), { key: 'ArrowUp' })
  fireEvent.keyDown(handle('In progress'), { key: 'ArrowDown' })
  expect(onOrder).toHaveBeenCalledTimes(1)
  finish(null)
  await waitFor(() => expect(onOrder).toHaveBeenCalledTimes(2))
  expect(onOrder).toHaveBeenLastCalledWith(['b', 'c', 'r', 'p', 'd'])
  finish(null)
})

it('saves a move made just after the one before it was saved, before the list is drawn again', async () => {
  let finish: (answer: null) => void = () => {}
  const onOrder = vi.fn(() => new Promise<null>((resolve) => { finish = resolve }))
  show({ onOrder })
  fireEvent.keyDown(handle('In progress'), { key: 'ArrowDown' })
  finish(null)
  // The answer is heard in these turns; React draws later.
  for (let i = 0; i < 10; i++) await Promise.resolve()
  fireEvent.keyDown(handle('In progress'), { key: 'ArrowDown' })
  expect(onOrder).toHaveBeenCalledTimes(2)
  expect(onOrder).toHaveBeenLastCalledWith(['b', 'r', 'c', 'p', 'd'])
  finish(null)
})

it('puts the rows back and says why when an order is refused', async () => {
  show({ onOrder: () => Promise.resolve('You’re offline.') })
  fireEvent.keyDown(handle('Review'), { key: 'ArrowUp' })
  const row = (await screen.findByTestId('row-error')).closest('li')!
  expect(names()).toEqual(['Backlog', 'In progress', 'Review', 'To check', 'Done'])
  expect(within(row).getByRole('button', { name: 'Move Review' })).toBeTruthy()
  expect(heard.at(-1)).toBe('You’re offline.')
})

it('drags a row with the pointer, never out of its kind, and Escape cancels', () => {
  const { onOrder } = show()
  screen.getAllByTestId('row').forEach((row) => {
    row.getBoundingClientRect = () => {
      const at = [...row.parentElement!.children].indexOf(row)
      return { top: at * 40, bottom: at * 40 + 40, height: 40 } as DOMRect
    }
  })
  const drag = (name: string, from: number, to: number) => {
    fireEvent.pointerDown(handle(name), { clientY: from, button: 0, isPrimary: true })
    fireEvent(window, new MouseEvent('pointermove', { clientY: to, cancelable: true }))
  }
  drag('In progress', 60, 110)
  expect(screen.getByTestId('row-drop-line').getAttribute('data-side')).toBe('after')
  fireEvent.keyDown(window, { key: 'Escape' })
  expect(screen.queryByTestId('row-drop-line')).toBeNull()
  fireEvent(window, new MouseEvent('pointerup'))
  expect(onOrder).not.toHaveBeenCalled()

  drag('In progress', 60, 900)
  fireEvent(window, new MouseEvent('pointerup'))
  expect(names()).toEqual(['Backlog', 'Review', 'To check', 'In progress', 'Done'])
  expect(onOrder).toHaveBeenCalledWith(['b', 'r', 'c', 'p', 'd'])
})

it('never saves an empty or repeated name: the row says so, and Escape brings the old one back', () => {
  const { onRename } = show()
  const field = nameOf('Review')
  for (const [typed, why] of [['  ', 'Give it a name.'], ['done', 'This name is already in the list.']]) {
    fireEvent.change(field, { target: { value: typed } })
    fireEvent.blur(field)
    expect(screen.getByRole('alert').textContent).toBe(why)
    expect(field.getAttribute('aria-describedby')).toBe(screen.getByRole('alert').id)
    expect(hasUnsaved()).toBe(true)
    fireEvent.keyDown(field, { key: 'Escape' })
    expect(field.value).toBe('Review')
    expect(screen.queryByRole('alert')).toBeNull()
  }
  expect(hasUnsaved()).toBe(false)
  expect(onRename).not.toHaveBeenCalled()
})

it('keeps a name the server refused, with the reason, until it is changed or sent again', async () => {
  const onRename = vi.fn(() => Promise.resolve('You’re offline.'))
  show({ onRename })
  const field = nameOf('Review')
  fireEvent.change(field, { target: { value: 'Checks' } })
  fireEvent.keyDown(field, { key: 'Enter' })
  expect((await screen.findByRole('alert')).textContent).toBe('You’re offline.')
  expect(field.value).toBe('Checks')
  fireEvent.blur(field)
  expect(onRename).toHaveBeenCalledTimes(1)
  fireEvent.keyDown(field, { key: 'Enter' })
  await waitFor(() => expect(onRename).toHaveBeenCalledTimes(2))
})

it('without actions it is only read', () => {
  render(<><h2 id="t">Statuses</h2><EditList noun="status" labelledBy="t" entries={entries} rowTestId="row" /></>)
  expect(screen.queryAllByRole('textbox')).toEqual([])
  expect(screen.queryAllByRole('button')).toEqual([])
  expect(screen.queryAllByRole('switch')).toEqual([])
  expect(screen.getAllByTestId('row')[3].textContent).toBe('To checkStartedWaits for a person')
})

it('shows an order someone else saved after its own', async () => {
  let finish: (answer: null) => void = () => {}
  const actions = { onRename: vi.fn(ok), onRemove: vi.fn(ok), onOrder: () => new Promise<null>((resolve) => { finish = resolve }) }
  const list = (rows: ListEntry[]) => <><h2 id="t">Statuses</h2><EditList noun="status" labelledBy="t" entries={rows} actions={actions} rowTestId="row" /></>
  const { rerender } = render(list(entries))
  fireEvent.keyDown(handle('Review'), { key: 'ArrowDown' })
  const [b, p, r, c, d] = entries
  rerender(list([b, r, p, c, d]))
  expect(names()).toEqual(['Backlog', 'In progress', 'To check', 'Review', 'Done'])
  finish(null)
  await waitFor(() => expect(names()).toEqual(['Backlog', 'Review', 'In progress', 'To check', 'Done']))
})

it('gives the focus of a row that goes to the button after the list', () => {
  const actions = { onRename: vi.fn(ok), onRemove: vi.fn(ok) }
  function List({ rows }: { rows: ListEntry[] }) {
    const next = useRef<HTMLButtonElement>(null)
    return <><h2 id="t">Statuses</h2><EditList noun="status" labelledBy="t" entries={rows} actions={actions} next={next} rowTestId="row" /><button ref={next}>New status</button></>
  }
  const { rerender } = render(<List rows={entries} />)
  screen.getByRole('button', { name: 'Actions for Review' }).focus()
  rerender(<List rows={entries.filter((e) => e.key !== 'r')} />)
  expect(document.activeElement).toBe(screen.getByRole('button', { name: 'New status' }))
})
