import type { Page } from '@playwright/test'
import { activate, test as base } from './test.ts'
import { spawn, type ChildProcess } from 'node:child_process'
import { mkdtempSync, readFileSync, readdirSync, rmSync, mkdirSync } from 'node:fs'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { nucleusBin as bin } from '../playwright.config.ts'

const root = fileURLToPath(new URL('../../test-results/fresh/', import.meta.url))

export type Fresh = {
  baseURL: string
  dataDir: string
  /** The one-time setup token, when started without a root password. */
  token?: string
  /** instance.db and its WAL files, concatenated. */
  instanceBytes: () => Buffer
}

/** Starts `nucleus serve` on a new data dir and a free port. */
async function start(env: Record<string, string>): Promise<{ fresh: Fresh; proc: ChildProcess }> {
  mkdirSync(root, { recursive: true })
  const dataDir = mkdtempSync(join(root, 'data-'))
  const proc = spawn(bin, ['serve', '--data', dataDir, '--listen', '127.0.0.1:0'], {
    env: { ...process.env, NUCLEUS_ROOT_PASSWORD: '', ...env },
    stdio: ['ignore', 'pipe', 'pipe'],
  })
  const wantToken = !env.NUCLEUS_ROOT_PASSWORD
  const fresh = await new Promise<Fresh>((resolve, reject) => {
    let out = ''
    let addr = ''
    let token: string | undefined
    const timer = setTimeout(() => reject(new Error(`server did not start:\n${out}`)), 15_000)
    proc.on('exit', (code) => reject(new Error(`server exited ${code}:\n${out}`)))
    proc.stderr!.on('data', (b) => (out += b))
    proc.stdout!.on('data', (b) => {
      out += b
      for (const line of out.split('\n')) {
        const m = /^NUCLEUS_SETUP_TOKEN=([0-9a-f]{64})$/.exec(line)
        if (m) token = m[1]
        if (line.startsWith('{') && line.includes('"msg":"serving"')) addr = JSON.parse(line).addr
      }
      if (addr && (token || !wantToken)) {
        clearTimeout(timer)
        resolve({
          baseURL: `http://${addr}`,
          dataDir,
          token,
          instanceBytes: () =>
            Buffer.concat(
              readdirSync(dataDir)
                .filter((f) => f.startsWith('instance.db'))
                .map((f) => readFileSync(join(dataDir, f))),
            ),
        })
      }
    })
  })
  return { fresh, proc }
}

/**
 * Stops the server and waits for it to exit, so its data dir can be removed:
 * Windows refuses to delete files a running process still holds open.
 */
async function stop(proc: ChildProcess) {
  if (proc.exitCode !== null || proc.signalCode !== null) return
  const exited = new Promise((resolve) => proc.once('exit', resolve))
  proc.kill()
  await exited
}

/**
 * `fresh`: a first start (setup token printed); `freshRoot`: root's password
 * set from the environment. Each test gets its own server, data dir and
 * in-memory rate limiter, and starts signed out.
 */
export const test = base.extend<{ fresh: Fresh; freshRoot: Fresh }>({
  storageState: { cookies: [], origins: [] },
  // oxlint-disable-next-line no-empty-pattern -- Playwright fixtures destructure their first argument.
  fresh: async ({}, provide) => {
    const { fresh, proc } = await start({})
    await provide(fresh)
    await stop(proc)
    rmSync(fresh.dataDir, { recursive: true, force: true })
  },
  // oxlint-disable-next-line no-empty-pattern -- as above.
  freshRoot: async ({}, provide) => {
    const { fresh, proc } = await start({ NUCLEUS_ROOT_PASSWORD: ROOT_PASSWORD })
    await provide(fresh)
    await stop(proc)
    rmSync(fresh.dataDir, { recursive: true, force: true })
  },
})

export const routedTest = test.extend({ serviceWorkers: 'block' })

export const ROOT_PASSWORD = 'correct horse battery'

export { expect } from './test.ts'

/** Signs in through the login form. */
export async function signInForm(page: Page, password = ROOT_PASSWORD) {
  await page.getByLabel('Username').fill('root')
  await page.getByLabel('Password', { exact: true }).fill(password)
  await activate(page.getByRole('button', { name: 'Sign in to Nucleus' }))
}
