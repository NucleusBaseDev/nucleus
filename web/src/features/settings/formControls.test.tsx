import { QueryClientProvider } from '@tanstack/react-query'
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import type { ReactNode } from 'react'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { kbFor } from '../../data/kb'
import { createQueryClient, sessionQuery } from '../../data/queries'
import { Wizard } from '../auth/Wizard'
import { IssueAttributes } from './IssueAttributes'
import { MembersScreen } from './MembersScreen'
import { SettingsPlaceContext } from './settingsPlace'
import type { SettingLevels } from './useSettingLevels'
import { ProjectCatalog } from './ProjectCatalog'
import { UsersScreen } from './UsersScreen'

// What each settings form sends for what is chosen in its controls.

vi.mock('@tanstack/react-router', async (original) => ({
  ...await original<object>(),
  useNavigate: () => vi.fn(),
  useRouterState: ({ select }: { select: (s: object) => unknown }) => select({ location: { pathname: '/settings/members' } }),
}))

const users = Array.from({ length: 12 }, (_, i) => ({ id: `u${i}`, username: `person ${i}`, createdAt: '2026-12-01T00:00:00Z', canManage: true }))
const org = { id: 'o', name: 'Build', mode: 'team', workspaces: [{ id: 'w', name: 'Shed', kbId: 'k', kbEnabled: true, homeFolderId: 'h' }] }
const project = {
  id: 'p', workspaceId: 'w', name: 'Roof', keyPrefix: 'ROOF', createdAt: '2026-12-01T00:00:00Z',
  statuses: [{ id: 's', name: 'To do', category: 'unstarted', rank: 'a', waitsForPerson: false }], types: [{ id: 't', name: 'Task', rank: 'a' }], labels: [], members: [], attributes: [],
}
const reads: [RegExp, unknown][] = [
  [/\/orgs\/o\/members/, { members: [] }],
  [/\/orgs\/o$/, org],
  [/\/users$/, { users }],
  [/\/attributes/, { attributes: [], used: 0, limit: 20 }],
  [/\/w\/w\/projects/, { projects: [project] }],
]

let sent: { name: string; payload: Record<string, unknown> }[]
let refused: boolean
beforeEach(() => {
  sent = []
  refused = false
  vi.stubGlobal('fetch', vi.fn(async (path: string, init: RequestInit = {}) => {
    const name = /\/cmd\/(.+)$/.exec(path)?.[1]
    if (name) {
      const { payload } = JSON.parse(String(init.body))
      sent.push({ name, payload })
      return refused ? Response.json({ code: 'forbidden', message: 'no' }, { status: 403 }) : Response.json({ result: { orgId: 'o', ...project } })
    }
    const answer = reads.find(([at]) => at.test(path.split('?')[0]))?.[1]
    return answer ? Response.json(answer) : Response.json({ code: 'not_found', message: path }, { status: 404 })
  }))
})
afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
  vi.useRealTimers()
})

function show(screenOf: ReactNode) {
  const qc = createQueryClient()
  qc.setQueryData(sessionQuery.queryKey, { setupRequired: false, user: { id: 'me', username: 'root', root: true, managesUsers: true, createsOrgs: true }, csrfToken: 'c' })
  kbFor(qc).issues.applyProject('o', project as never)
  render(<QueryClientProvider client={qc}>{screenOf}</QueryClientProvider>)
}
const field = (name: string) => screen.findByRole('combobox', { name })
async function pick(name: string, option: string) {
  fireEvent.click(await field(name))
  fireEvent.click(screen.getByRole('option', { name: option }))
}
const press = (name: string) => fireEvent.click(screen.getByRole('button', { name }))
const lastSent = (name: string) => waitFor(() => {
  const last = sent.at(-1)
  expect(last?.name).toBe(name)
  return last!.payload
})

it('Members: gives the searched person the chosen role on the chosen level', async () => {
  show(<SettingsPlaceContext.Provider value={{ orgId: 'o', orgs: [], search: { org: 'o' }, levels: {} as SettingLevels }}><MembersScreen /></SettingsPlaceContext.Provider>)
  await pick('Level', 'Shed (workspace)')
  await screen.findByTestId('no-members')
  press('Give role')
  expect(sent).toEqual([])
  const person = await field('Person')
  expect(person.getAttribute('aria-invalid')).toBe('true')
  expect(document.getElementById(person.getAttribute('aria-describedby')!)?.textContent).toBe('Choose a person.')
  fireEvent.keyDown(person, { key: '1' })
  fireEvent.change(document.activeElement!, { target: { value: '11' } })
  fireEvent.keyDown(document.activeElement!, { key: 'Enter' })
  expect(person.textContent).toBe('person 11')
  expect(person.getAttribute('aria-invalid')).toBeNull()
  await pick('Role', 'Editor')
  press('Give role')
  expect(await lastSent('org.GrantRole')).toEqual({ orgId: 'o', userId: 'u11', resourceKind: 'workspace', resourceId: 'w', role: 'editor' })
  await waitFor(() => expect(person.textContent).toBe('Choose a person…'))
})

it('Users: turns the permission on, and goes back with the reason when it is refused', async () => {
  refused = true
  show(<UsersScreen />)
  const row = within((await screen.findAllByTestId('user-row'))[1])
  const box = row.getByRole<HTMLInputElement>('checkbox', { name: 'Can create organizations' })
  fireEvent.click(box)
  expect(box.disabled).toBe(false)
  expect(await lastSent('org.SetOrgCreator')).toEqual({ userId: 'u1', allowed: true })
  expect(box.getAttribute('aria-describedby')).toBe((await row.findByRole('alert')).id)
  expect(box.checked).toBe(false)
  expect(box.getAttribute('aria-invalid')).toBe('true')
})

it('Issue attributes: sends the chosen type', async () => {
  show(<IssueAttributes orgId="o" canEdit />)
  fireEvent.change(await screen.findByLabelText('New attribute name'), { target: { value: 'Team' } })
  await pick('New attribute type', 'Select')
  fireEvent.change(screen.getByLabelText('New attribute options'), { target: { value: 'Core, Web' } })
  press('Add attribute')
  expect(await lastSent('issues.DefineAttribute')).toMatchObject({ orgId: 'o', name: 'Team', type: 'select', options: ['Core', 'Web'] })
})

it('Project: sends the kind of a status and the color of a label', async () => {
  show(<ProjectCatalog orgId="o" workspaceId="w" projectId="p" />)
  fireEvent.click(await screen.findByRole('button', { name: 'New status' }))
  fireEvent.change(screen.getByLabelText('New status name'), { target: { value: 'Shipped' } })
  await pick('New status kind', 'Done')
  press('Add')
  expect(await lastSent('issues.CreateStatus')).toMatchObject({ projectId: 'p', name: 'Shipped', category: 'done' })
  await waitFor(() => expect(document.activeElement).toBe(screen.getByRole('button', { name: 'New status' })))
  press('New label')
  const violet = screen.getByRole<HTMLInputElement>('radio', { name: 'Violet' })
  fireEvent.click(violet)
  expect(violet.checked).toBe(true)
  fireEvent.change(screen.getByLabelText('New label name'), { target: { value: 'Design' } })
  press('Add')
  expect(await lastSent('issues.CreateLabel')).toMatchObject({ projectId: 'p', name: 'Design', color: 'violet' })
})

it('Project: sends which status waits for a person, and says why it is refused', async () => {
  show(<ProjectCatalog orgId="o" workspaceId="w" projectId="p" />)
  const waits = await screen.findByRole('switch', { name: 'Waits for a person: To do' })
  fireEvent.click(waits)
  expect(await lastSent('issues.SetStatusWaits')).toEqual({ orgId: 'o', projectId: 'p', statusId: 's', waitsForPerson: true })
  await waitFor(() => expect(waits.getAttribute('aria-busy')).toBeNull())
  refused = true
  fireEvent.click(waits)
  expect((await screen.findByTestId('row-error')).textContent).toBe('Only an admin of this project changes it.')
  expect(waits.getAttribute('aria-checked')).toBe('false')
})

it('The wizard: sends how you will work', async () => {
  show(<Wizard firstRun={false} />)
  fireEvent.change(screen.getByLabelText('Organization name'), { target: { value: 'Build' } })
  press('Continue')
  const team = await screen.findByRole('radio', { name: /^A team/ }, { timeout: 3000 })
  expect(screen.getByRole<HTMLInputElement>('radio', { name: /^Just me/ }).checked).toBe(true)
  fireEvent.click(team)
  press('Open Nucleus')
  expect(await lastSent('org.SetOrgMode')).toMatchObject({ mode: 'team' })
})
