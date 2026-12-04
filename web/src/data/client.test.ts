import { afterEach, describe, expect, it, vi } from 'vitest'
import { ApiError, command, getJSON, health, setCommandRefusedListener } from './client'

function respond(status: number, body: unknown) {
  vi.stubGlobal(
    'fetch',
    vi.fn(async () => new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })),
  )
}

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('data client', () => {
  it('returns parsed JSON', async () => {
    respond(200, { status: 'ok' })
    await expect(health()).resolves.toEqual({ status: 'ok' })
  })

  it('turns AD-18 bodies into ApiError', async () => {
    respond(404, { code: 'not_found', message: 'no route' })
    const err = await getJSON('/api/v1/x').catch((e: unknown) => e)
    expect(err).toBeInstanceOf(ApiError)
    expect(err).toMatchObject({ status: 404, code: 'not_found', message: 'no route' })
  })

  it('maps non-AD-18 failures to unavailable', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => new Response('oops', { status: 502 })))
    await expect(getJSON('/x')).rejects.toMatchObject({ status: 502, code: 'unavailable' })
  })

  it('maps network failures to unavailable', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => Promise.reject(new TypeError('offline'))))
    await expect(getJSON('/x')).rejects.toMatchObject({ status: 0, code: 'unavailable' })
  })

  it('uses keepalive only below the UTF-8 request-size limit', async () => {
    const sent: RequestInit[] = []
    vi.stubGlobal('fetch', vi.fn(async (_url: string, init: RequestInit) => {
      sent.push(init)
      return new Response('{"result":{}}', { status: 200, headers: { 'Content-Type': 'application/json' } })
    }))
    const commandId = 'test-command'
    const overhead = new TextEncoder().encode(JSON.stringify({ commandId, payload: { text: '' } })).byteLength
    await command('kb.UpdatePageContent', { text: 'a'.repeat(59_999 - overhead) }, commandId, { keepalive: true })
    await command('kb.UpdatePageContent', { text: 'a'.repeat(60_000 - overhead) }, commandId, { keepalive: true })
    await command('kb.UpdatePageContent', { text: '🌍'.repeat(15_000) }, commandId, { keepalive: true })
    await command('kb.UpdatePageContent', { text: 'small' }, commandId)

    expect(sent.map((s) => s.keepalive)).toEqual([true, false, false, false])
    expect(new TextEncoder().encode(sent[0].body as string).byteLength).toBe(59_999)
    expect(new TextEncoder().encode(sent[1].body as string).byteLength).toBe(60_000)
  })

  it('reports a refused command in an organization, so access is read again', async () => {
    const refused: string[] = []
    setCommandRefusedListener((orgId) => refused.push(orgId))
    try {
      respond(403, { code: 'forbidden', message: 'no' })
      await expect(command('kb.RenamePage', { orgId: 'o1', pageId: 'p' })).rejects.toBeInstanceOf(ApiError)
      respond(404, { code: 'not_found', message: 'no' })
      await expect(command('kb.RenamePage', { orgId: 'o2', pageId: 'p' })).rejects.toBeInstanceOf(ApiError)
      // Other failures, and commands outside an organization, are not refusals of a role.
      respond(409, { code: 'conflict', message: 'taken' })
      await expect(command('kb.RenamePage', { orgId: 'o3', pageId: 'p' })).rejects.toBeInstanceOf(ApiError)
      respond(403, { code: 'forbidden', message: 'no' })
      await expect(command('org.CreateUser', { userId: 'u' })).rejects.toBeInstanceOf(ApiError)
      expect(refused).toEqual(['o1', 'o2'])
    } finally {
      setCommandRefusedListener(undefined)
    }
  })
})
