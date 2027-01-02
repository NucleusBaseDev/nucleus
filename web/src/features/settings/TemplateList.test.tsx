import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { createRef, useState } from 'react'
import { afterEach, expect, it, vi } from 'vitest'
import { TemplateList } from './TemplateList'

afterEach(cleanup)

type Item = { name: string; category?: 'backlog' | 'unstarted' | 'started' | 'done' }
const start: Item[] = [
  { name: 'Todo', category: 'unstarted' },
  { name: 'Working', category: 'started' },
  { name: 'Review', category: 'started' },
  { name: 'Done', category: 'done' },
]

const saved = vi.fn<(items: Item[]) => void>()
/** As the settings row around it: what is saved comes back as the value. */
function Level({ inherited = false }) {
  const [value, setValue] = useState(start)
  const [own, setOwn] = useState(!inherited)
  return (
    <>
      <p id="t" tabIndex={-1}>Statuses for new projects</p>
      <TemplateList statuses value={value} own={own} changeFor="Shed" busy={false} labelledBy="t" describedBy="t" next={createRef()} onOwn={() => setOwn(true)}
        onSave={async (next) => {
          saved(next)
          setValue(next)
        }} />
    </>
  )
}
const field = (name: string) => screen.getByRole<HTMLInputElement>('textbox', { name: `Status ${name} name` })
const shown = () => screen.getAllByRole('textbox').map((el) => (el as HTMLInputElement).value)
async function menu(name: string, item: string, role: 'menuitem' | 'menuitemradio' = 'menuitem') {
  fireEvent.keyDown(screen.getByRole('button', { name: `Actions for ${name}` }), { key: 'Enter' })
  fireEvent.click(await screen.findByRole(role, { name: item }))
}

it('an inherited list is only read until the level makes it its own', () => {
  render(<Level inherited />)
  expect(screen.queryAllByRole('textbox')).toEqual([])
  expect(screen.getAllByRole('button').map((b) => b.textContent)).toEqual(['Change for Shed'])
  fireEvent.click(screen.getByRole('button'))
  expect(shown()).toEqual(['Todo', 'Working', 'Review', 'Done'])
})

it('saves each change at once: a name keeps its field, a kind moves the row', async () => {
  render(<Level />)
  const working = field('Working')
  fireEvent.change(working, { target: { value: 'In progress' } })
  fireEvent.keyDown(working, { key: 'Enter' })
  await waitFor(() => expect(field('In progress')).toBe(working))
  expect(saved.mock.lastCall![0].map((i) => i.name)).toEqual(['Todo', 'In progress', 'Review', 'Done'])

  await menu('Review', 'Backlog', 'menuitemradio')
  await waitFor(() => expect(shown()).toEqual(['Review', 'Todo', 'In progress', 'Done']))
  expect(saved.mock.lastCall![0][0]).toEqual({ name: 'Review', category: 'backlog' })

  await menu('Todo', 'Remove')
  await waitFor(() => expect(shown()).toEqual(['Review', 'In progress', 'Done']))
})

it('keeps the last Done status', async () => {
  saved.mockClear()
  render(<Level />)
  await menu('Done', 'Started', 'menuitemradio')
  expect((await screen.findByTestId('row-error')).textContent).toBe('A project needs at least one Done status.')
  fireEvent.keyDown(screen.getByRole('button', { name: 'Actions for Done' }), { key: 'Enter' })
  const remove = await screen.findByRole('menuitem', { name: 'Remove' })
  expect(remove.getAttribute('aria-disabled')).toBe('true')
  expect(within(remove).getByText('The only Done status')).toBeTruthy()
  expect(saved).not.toHaveBeenCalled()
})
