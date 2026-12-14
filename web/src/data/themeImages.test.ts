import { afterEach, expect, it, vi } from 'vitest'
import { setCsrfToken } from './client'
import { themeImageError, uploadThemeImage } from './themeImages'

afterEach(() => {
  setCsrfToken('')
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

const file = new File(['image'], 'logo.png', { type: 'image/png' })

function prepare(status = 200) {
  const image = { width: 4000, height: 2000, close: vi.fn() }
  vi.stubGlobal('createImageBitmap', vi.fn().mockResolvedValue(image))
  const drawImage = vi.fn()
  vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue({ drawImage } as unknown as CanvasRenderingContext2D)
  const blob = new Blob(['compressed'], { type: 'image/webp' })
  const encode = vi.spyOn(HTMLCanvasElement.prototype, 'toBlob').mockImplementation((done) => done(blob))
  const fetch = vi.fn().mockResolvedValue(new Response(JSON.stringify(status === 200 ? { id: 'saved' } : { code: 'forbidden' }), { status }))
  vi.stubGlobal('fetch', fetch)
  return { image, drawImage, encode, blob, fetch }
}

it.each([['logo', 512], ['cover', 1920], ['background', 2560]] as const)('resizes %s proportionally before the scoped upload', async (kind, width) => {
  const { image, drawImage, encode, blob, fetch } = prepare()
  setCsrfToken('token')
  await expect(uploadThemeImage({ orgId: 'o', workspaceId: 'w' }, file, kind)).resolves.toBe('saved')
  expect(drawImage).toHaveBeenCalledWith(image, 0, 0, width, width / 2)
  expect(encode).toHaveBeenCalledWith(expect.any(Function), 'image/webp', 0.86)
  expect(fetch).toHaveBeenCalledWith('/api/v1/theme-assets?orgId=o&workspaceId=w', expect.objectContaining({
    body: blob, headers: expect.objectContaining({ 'Content-Type': 'image/webp', 'X-CSRF-Token': 'token' }),
  }))
  expect(image.close).toHaveBeenCalled()
})

it('explains decoding and permission failures', async () => {
  const { image, fetch } = prepare(403)
  expect(await uploadThemeImage({}, file, 'logo').catch(themeImageError)).toContain('access')
  expect(image.close).toHaveBeenCalled()
  vi.stubGlobal('createImageBitmap', vi.fn().mockRejectedValue(new Error()))
  expect(await uploadThemeImage({}, file, 'logo').catch(themeImageError)).toContain('open this image')
  expect(fetch).toHaveBeenCalledTimes(1)
})
