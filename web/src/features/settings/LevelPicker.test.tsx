import { cleanup, fireEvent, render, screen, within } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import type { OrgDetail } from '../../data/api.gen'
import { LevelPicker } from './LevelPicker'
import type { LevelChoice } from './useSettingLevels'

afterEach(cleanup)

const orgId = 'o'
const org = {
  id: orgId, name: 'Acme', rootAccess: false,
  workspaces: [{ id: 'w1', name: 'Design' }, { id: 'w2', name: 'Build' }],
} as OrgDetail
const instance: LevelChoice = { level: 'instance', id: '', name: 'Instance', at: {} }
const acme: LevelChoice = { level: 'org', id: orgId, name: 'Acme', at: { orgId } }
const design: LevelChoice = { level: 'workspace', id: 'w1', name: 'Design', at: { orgId, workspaceId: 'w1' } }
const build: LevelChoice = { level: 'workspace', id: 'w2', name: 'Build', at: { orgId, workspaceId: 'w2' } }
const logo: LevelChoice = { level: 'project', id: 'p1', name: 'Logo', detail: 'LOG', at: { orgId, workspaceId: 'w1', projectId: 'p1' } }
const api: LevelChoice = { level: 'project', id: 'p2', name: 'API', detail: 'API', at: { orgId, workspaceId: 'w2', projectId: 'p2' } }
const all = [instance, acme, design, logo, build, api]
const orgs = [{ id: orgId, name: 'Acme' }, { id: 'x', name: 'Other' }]

function setup(chosen: LevelChoice, choices = all, props: Partial<Parameters<typeof LevelPicker>[0]> = {}) {
  const onChoose = vi.fn()
  const onChooseOrg = vi.fn()
  render(<LevelPicker choices={choices} chosen={chosen} org={org} orgs={orgs} onChoose={onChoose} onChooseOrg={onChooseOrg} {...props} />)
  return { onChoose, onChooseOrg }
}

const steps = () => within(screen.getByRole('navigation', { name: 'Settings level' })).getAllByRole('listitem').map((li) => li.textContent)
/** Opens a step's menu from the keyboard and returns its options. */
function open(name: string) {
  fireEvent.keyDown(screen.getByRole('button', { name }), { key: 'Enter' })
  return within(screen.getByRole('menu')).getAllByRole('menuitemradio')
}

it('shows the path to the open project and marks it', () => {
  setup(api)
  expect(steps()).toEqual(['Instance›', 'Acme›', 'BBuild›', 'APIAPI'])
  expect(screen.getByRole('button', { name: 'Project: API API' }).getAttribute('aria-current')).toBe('location')
  expect(screen.getAllByRole('button').filter((b) => b.hasAttribute('aria-current'))).toHaveLength(1)
})

it('offers every level: a step switches there, the steps below the open level go deeper', () => {
  const { onChoose, onChooseOrg } = setup(design)
  const cases: [string, number, LevelChoice][] = [
    ['Organization: Acme', 0, acme], ['Workspace: Design', 1, build],
    ['Choose a project', 0, logo], ['Choose a project', 1, api],
  ]
  for (const [step, i, choice] of cases) {
    fireEvent.click(open(step)[i])
    expect(onChoose).toHaveBeenLastCalledWith(choice)
  }
  fireEvent.click(screen.getByRole('button', { name: 'Instance' }))
  expect(onChoose).toHaveBeenLastCalledWith(instance)
  // Another organization's levels are not known yet.
  fireEvent.click(open('Organization: Acme')[1])
  expect(onChooseOrg).toHaveBeenCalledWith('x')
})

it('groups the projects by workspace, the path’s own first, and checks the open level', () => {
  setup(build)
  expect(open('Choose a project').map((o) => o.textContent)).toEqual(['APIAPI', 'LogoLOG'])
  fireEvent.keyDown(screen.getByRole('menu'), { key: 'Escape' })
  expect(open('Workspace: Build').map((o) => o.getAttribute('aria-checked'))).toEqual(['false', 'true'])
})

it('names the levels a project-only member can’t open, and offers only theirs', () => {
  const { onChoose } = setup(logo, [logo, api], { orgs: [orgs[0]] })
  expect(steps()).toEqual(['Acme›', 'DDesign›', 'LogoLOG'])
  expect(screen.getAllByRole('button')).toHaveLength(1)
  fireEvent.click(open('Project: Logo LOG')[1])
  expect(onChoose).toHaveBeenCalledWith(api)
})

it('names the organization step when no organization is open', () => {
  setup(instance, [instance], { org: undefined })
  expect(screen.getByRole('button', { name: 'Choose an organization' })).toBeTruthy()
})
