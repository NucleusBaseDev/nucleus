import { afterEach, describe, expect, it, vi } from 'vitest'
import { ApiError } from './client'
import { fileUrl, formatBytes, isRasterImage, isVideoFile, tooLargeCopy, uploadErrorCopy, uploadFile, uploadRefusal, VIDEO_COPY } from './files'

afterEach(() => {
  vi.unstubAllGlobals()
})

const file = (name: string, type: string, size = 4) => new File([new Uint8Array(size)], name, { type })

describe('files data', () => {
  it('serves a file through its item', () => {
    expect(fileUrl('o1', 'f1', { kind: 'page', id: 'p1' })).toBe('/files/o1/f1?page=p1')
    expect(fileUrl('o1', 'f1', { kind: 'issue', id: 'i 1' })).toBe('/files/o1/f1?issue=i%201')
  })

  it('formats sizes in binary units', () => {
    expect(formatBytes(0)).toBe('0 B')
    expect(formatBytes(1023)).toBe('1023 B')
    expect(formatBytes(1536)).toBe('1.5 KB')
    expect(formatBytes(312 * 1024)).toBe('312 KB')
    expect(formatBytes(25 << 20)).toBe('25 MB')
    expect(formatBytes(1024 << 20)).toBe('1 GB')
  })

  it('tells videos by type or name, and raster images by type', () => {
    expect(isVideoFile({ name: 'a.bin', type: 'video/mp4' })).toBe(true)
    expect(isVideoFile({ name: 'clip.MOV', type: '' })).toBe(true)
    expect(isVideoFile({ name: 'notes.ts', type: '' })).toBe(false)
    expect(isVideoFile({ name: 'a.png', type: 'image/png' })).toBe(false)
    expect(isRasterImage({ type: 'image/webp' })).toBe(true)
    expect(isRasterImage({ type: 'image/svg+xml' })).toBe(false)
  })

  it('refuses before sending: videos, then files over the limit', () => {
    expect(uploadRefusal({ name: 'a.mp4', type: 'video/mp4', size: 1 }, 10)).toBe(VIDEO_COPY)
    expect(uploadRefusal({ name: 'a.pdf', type: 'application/pdf', size: 11 }, 10)).toBe(tooLargeCopy(10))
    expect(uploadRefusal({ name: 'a.pdf', type: 'application/pdf', size: 10 }, 10)).toBeNull()
    expect(uploadRefusal({ name: 'a.pdf', type: 'application/pdf', size: 10 }, undefined)).toBeNull()
    expect(tooLargeCopy(25 << 20)).toBe('This file is over the 25 MB upload limit.')
    expect(VIDEO_COPY).toBe('Videos can’t be uploaded. Paste a link instead.')
  })

  it('words server refusals', () => {
    expect(uploadErrorCopy(new ApiError(400, 'validation', 'x', { reason: 'video' }))).toBe(VIDEO_COPY)
    expect(uploadErrorCopy(new ApiError(413, 'too_large', 'x', { limit: 1 << 20 }))).toBe('This file is over the 1 MB upload limit.')
    expect(uploadErrorCopy(new ApiError(403, 'forbidden', 'x'))).toBe('You can’t add files here.')
    expect(uploadErrorCopy(new Error('boom'))).toBe('Couldn’t upload the file. Try again.')
  })

  it('uploads the raw body into the item and returns the file', async () => {
    const calls: [string, RequestInit][] = []
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url: string, init: RequestInit) => {
        calls.push([url, init])
        const info = { id: 'f1', name: 'a.png', size: 4, contentType: 'image/png', ref: 'nucleus://file/f1' }
        return new Response(JSON.stringify({ file: info }), { status: 200, headers: { 'Content-Type': 'application/json' } })
      }),
    )
    const f = file('a.png', 'image/png')
    await expect(uploadFile('o1', { kind: 'page', id: 'p1' }, f, 100)).resolves.toMatchObject({ id: 'f1', contentType: 'image/png' })
    expect(calls).toHaveLength(1)
    const [url, init] = calls[0]
    expect(url).toBe('/api/v1/o/o1/files?page=p1&name=a.png')
    expect(init.method).toBe('POST')
    expect(init.body).toBe(f)
    expect((init.headers as Record<string, string>)['Content-Type']).toBe('image/png')
  })

  it('sends nothing for a refused file, and words a server refusal', async () => {
    const fetch = vi.fn(async () => new Response(JSON.stringify({ code: 'too_large', message: 'x', details: { limit: 2048 } }), { status: 413 }))
    vi.stubGlobal('fetch', fetch)
    await expect(uploadFile('o1', { kind: 'page', id: 'p1' }, file('clip.webm', ''), 100)).rejects.toThrow(VIDEO_COPY)
    await expect(uploadFile('o1', { kind: 'page', id: 'p1' }, file('big.zip', 'application/zip', 200), 100)).rejects.toThrow(tooLargeCopy(100))
    expect(fetch).not.toHaveBeenCalled()
    await expect(uploadFile('o1', { kind: 'issue', id: 'i1' }, file('a.zip', 'application/zip'), undefined)).rejects.toThrow('This file is over the 2 KB upload limit.')
  })
})
