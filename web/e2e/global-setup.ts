import { request, type FullConfig } from '@playwright/test'
import { v7 as uuidv7 } from 'uuid'
import { E2E_ROOT_PASSWORD } from '../playwright.config.ts'

/**
 * Signs root in on the shared server, saves the session cookie for every
 * spec, and creates the organization the KB and editor specs write into.
 * Specs that need no organization start a fresh server (fresh-server.ts).
 */
export default async function globalSetup(config: FullConfig) {
  const { baseURL, storageState } = config.projects[0].use
  const ctx = await request.newContext({ baseURL })
  const res = await ctx.post('/api/v1/cmd/org.SignIn', {
    data: { commandId: uuidv7(), payload: { username: 'root', password: E2E_ROOT_PASSWORD } },
  })
  if (!res.ok()) throw new Error(`e2e sign-in failed: ${res.status()} ${await res.text()}`)
  const csrf = (await res.json()).session.csrfToken as string
  const org = await ctx.post('/api/v1/cmd/org.CreateOrg', {
    headers: { 'X-CSRF-Token': csrf },
    data: { commandId: uuidv7(), payload: { orgId: uuidv7(), name: 'E2E' } },
  })
  if (!org.ok()) throw new Error(`e2e org failed: ${org.status()} ${await org.text()}`)
  await ctx.storageState({ path: storageState as string })
  await ctx.dispose()
}
