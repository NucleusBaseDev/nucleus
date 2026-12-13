import { afterEach, describe, expect, it, vi } from 'vitest'
import { ApiError } from './client'
import { markdownToDoc } from './paste'

afterEach(() => {
  vi.unstubAllGlobals()
})

const reply = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })

describe('markdownToDoc', () => {
  it('posts the raw Markdown and returns the tree', async () => {
    const calls: [string, RequestInit][] = []
    const tree = { schemaVersion: 1, content: [{ type: 'heading', attrs: { id: 'x', level: 1 }, content: [{ type: 'text', text: 'T' }] }] }
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url: string, init: RequestInit) => {
        calls.push([url, init])
        return reply(200, { doc: tree })
      }),
    )
    expect(await markdownToDoc('# T\n')).toEqual(tree)
    expect(calls[0][0]).toBe('/api/v1/paste/markdown')
    expect(calls[0][1].method).toBe('POST')
    expect((calls[0][1].headers as Record<string, string>)['Content-Type']).toBe('text/markdown; charset=utf-8')
    expect(await (calls[0][1].body as Blob).text()).toBe('# T\n')
  })

  it('rejects refusals and answers that are not a tree', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => reply(413, { code: 'too_large', message: 'x' })))
    await expect(markdownToDoc('x')).rejects.toBeInstanceOf(ApiError)
    vi.stubGlobal('fetch', vi.fn(async () => reply(200, { doc: { content: 'no' } })))
    await expect(markdownToDoc('x')).rejects.toBeInstanceOf(ApiError)
  })
})
