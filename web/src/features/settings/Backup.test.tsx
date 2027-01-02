import { createMemoryHistory } from '@tanstack/react-router'
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { App } from '../../App'
import { createQueryClient } from '../../data/queries'

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

function open(answer: (path: string, init: RequestInit) => Response, root = true) {
  const requests: { path: string; method?: string; body: unknown }[] = []
  vi.stubGlobal('fetch', vi.fn(async (path: string, init: RequestInit = {}) => {
    if (path === '/api/v1/session') return Response.json({ user: { id: 'me', username: root ? 'root' : 'admin', root, createsOrgs: true }, csrfToken: 'c' })
    if (path === '/api/v1/orgs') return Response.json({ orgs: [] })
    if (path === '/healthz') return Response.json({ status: 'ok' })
    if (path === '/api/v1/settings') return Response.json({ level: 'instance', canEdit: true, settings: [] })
    if (path.startsWith('/api/backup')) {
      requests.push({ path, method: init.method, body: init.body && JSON.parse(String(init.body)) })
      return answer(path, init)
    }
    return Response.json({ code: 'not_found' }, { status: 404 })
  }))
  window.scrollTo = () => {}
  const history = createMemoryHistory({ initialEntries: ['/'] })
  render(<App history={history} queryClient={createQueryClient()} />)
  return { requests, history }
}

async function showBackup() {
  fireEvent.click(await screen.findByRole('link', { name: 'Instance settings' }))
  fireEvent.click(await screen.findByRole('link', { name: 'Backups' }))
}

const field = (name: string) => screen.getByLabelText(name) as HTMLInputElement
const enter = (name: string, value: string) => fireEvent.change(field(name), { target: { value } })
const start = () => screen.getByRole('button', { name: 'Start backup' }) as HTMLButtonElement
const error = () => Response.json({ code: 'unavailable' }, { status: 503 })

it('hides instance settings before setup and rejects a direct instance link for a non-root account', async () => {
  const { history, requests } = open(error, false)
  await screen.findByTestId('no-org')
  expect(screen.queryByRole('link', { name: 'Instance settings' })).toBeNull()
  history.push('/settings/level?level=instance')
  await screen.findByTestId('not-found')
  expect(screen.queryByRole('link', { name: 'Backups' })).toBeNull()
  history.push('/settings/backups')
  await screen.findByText('Only root makes backups.')
  expect(requests).toEqual([])
})

it('says how many pages of a completed backup have no Markdown copy', async () => {
  const run = { destination: 'local', status: 'completed', setName: 'set-a' }
  let pagesMissing: number | undefined = 1
  open(() => Response.json({ run: { ...run, pagesMissing } }))
  await showBackup()
  await screen.findByText(/set-a · 1 page has no Markdown copy; see pages\/README\.md/)
  pagesMissing = 12
  fireEvent.click(start())
  await screen.findByText(/12 pages have no Markdown copy/)
  pagesMissing = undefined
  fireEvent.click(start())
  await waitFor(() => expect(screen.queryByText(/Markdown copy/)).toBeNull())
  expect(screen.getByText(/Local backup completed/)).toBeTruthy()
})

it('requires paired keys, clears them on save and omits both when retaining credentials', async () => {
  const target = { endpoint: 'https://storage.example', bucket: 'copies', region: 'north' }
  const s3 = { ...target, hasCredentials: true }
  let failSave = true
  const { requests } = open((path, init) => {
    if (path === '/api/backup/s3' && failSave) {
      failSave = false
      return error()
    }
    if (path === '/api/backup/s3') return Response.json({ s3: { ...s3, prefix: JSON.parse(String(init.body)).prefix } })
    if (path === '/api/backup/runs') return Response.json({ s3, run: { destination: 's3', status: 'completed', setName: 'set-a' } })
    return Response.json({})
  })
  await showBackup()
  const destination = await screen.findByRole('combobox', { name: 'Destination' })
  const s3Choice = () => {
    fireEvent.click(destination)
    return screen.getByRole('option', { name: 'S3' })
  }
  expect(destination.textContent).toBe('Local')
  expect(s3Choice().getAttribute('aria-disabled')).toBe('true')
  fireEvent.keyDown(document.activeElement!, { key: 'Escape' })
  const save = screen.getByRole('button', { name: 'Save S3 destination' })
  enter('HTTPS endpoint', target.endpoint)
  enter('Region', target.region)
  enter('Bucket', target.bucket)
  enter('Access key', 'key')
  fireEvent.click(save)
  await screen.findByText(/Enter both/)
  expect(requests).toHaveLength(1)
  enter('Secret key', 'secret')
  fireEvent.click(save)
  await screen.findByText(/Couldn’t save the S3 destination/)
  expect(field('Secret key').value).toBe('secret')
  fireEvent.click(save)
  await screen.findByText('S3 destination saved.')
  expect(requests[2]).toEqual({ method: 'PUT', path: '/api/backup/s3', body: { ...target, accessKey: 'key', secretKey: 'secret' } })
  for (const name of ['Access key', 'Secret key']) {
    expect(field(name).type).toBe('password')
    expect(field(name).value).toBe('')
  }
  enter('Prefix (optional)', 'daily')
  fireEvent.click(save)
  await screen.findByText('S3 destination saved.')
  expect(requests[3].body).toEqual({ ...target, prefix: 'daily' })
  fireEvent.click(s3Choice())
  expect(destination.textContent).toBe('S3')
  fireEvent.click(start())
  await screen.findByText(/S3 backup completed · set-a/)
  expect(destination.textContent).toBe('Local')
  expect(requests[4]).toEqual({ method: 'POST', path: '/api/backup/runs', body: { destination: 's3' } })
})

it('retries a failed load and run, then resumes polling when returning to Backup', async () => {
  const running = { destination: 'local', status: 'running' }
  const answers = [error(), Response.json({}), Response.json({ run: { ...running, status: 'failed', error: 'Disk full' } }),
    Response.json({ run: running }), Response.json({ run: running }), Response.json({ run: { ...running, status: 'completed', setName: 'set-b' } })]
  const { requests } = open(() => answers.shift() ?? error())
  await showBackup()
  fireEvent.click(await screen.findByRole('button', { name: 'Retry' }))
  fireEvent.click(await screen.findByRole('button', { name: 'Start backup' }))
  await screen.findByText(/Local backup failed · Disk full/)
  fireEvent.click(start())
  await screen.findByText('Local backup running')
  expect(start().getAttribute('aria-disabled')).toBe('true')
  expect(requests[3].body).toEqual({ destination: 'local' })
  fireEvent.click(screen.getByRole('link', { name: 'General' }))
  await screen.findByRole('heading', { name: 'General' })
  fireEvent.click(screen.getByRole('link', { name: 'Backups' }))
  await screen.findByText('Local backup running')
  expect(start().getAttribute('aria-disabled')).toBe('true')
  await screen.findByText(/Local backup completed · set-b/, {}, { timeout: 3000 })
  expect(start().hasAttribute('aria-disabled')).toBe(false)
})
