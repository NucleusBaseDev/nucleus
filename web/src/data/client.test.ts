import { afterEach, describe, expect, it, vi } from 'vitest'
import { ApiError, getJSON, health } from './client'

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
})
