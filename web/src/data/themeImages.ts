import type { ThemeAssetJSON } from './api.gen'
import { ApiError, postRaw } from './client'
import { settingsPath, type SettingsAt } from './settings'

const longestEdge = { logo: 512, cover: 1920, background: 2560 }
const maxBytes = 2 * 1024 * 1024

class ImageError extends Error {}

export async function uploadThemeImage(at: SettingsAt, file: File, kind: keyof typeof longestEdge): Promise<string> {
  if (!['image/png', 'image/jpeg', 'image/webp', 'image/gif', 'image/avif'].includes(file.type)) {
    throw new ImageError('Choose a PNG, JPEG, WebP, GIF or AVIF image.')
  }
  let image: ImageBitmap
  try {
    image = await createImageBitmap(file)
  } catch {
    throw new ImageError('Couldn’t open this image. Try a different PNG or JPEG.')
  }
  try {
    const ratio = Math.min(1, longestEdge[kind] / Math.max(image.width, image.height))
    const canvas = document.createElement('canvas')
    canvas.width = Math.max(1, Math.round(image.width * ratio))
    canvas.height = Math.max(1, Math.round(image.height * ratio))
    const context = canvas.getContext('2d')
    if (!context) throw new ImageError('Couldn’t prepare this image. Try a smaller file.')
    context.drawImage(image, 0, 0, canvas.width, canvas.height)
    const path = settingsPath(at).replace('/settings', '/theme-assets')
    for (const quality of [0.86, 0.7, 0.5]) {
      const blob = await new Promise<Blob | null>((resolve) => canvas.toBlob(resolve, 'image/webp', quality))
      if (blob?.type !== 'image/webp' && blob?.type !== 'image/png') {
        throw new ImageError('Couldn’t prepare this image. Try a smaller file.')
      }
      if (blob.size <= maxBytes) return (await postRaw<ThemeAssetJSON>(path, blob, blob.type)).id
      // Browsers that cannot encode WebP return lossless PNG. Quality
      // retries would return the same bytes for that format.
      if (blob.type === 'image/png') break
    }
    throw new ImageError('The compressed image exceeds 2 MiB. Choose a smaller file.')
  } finally {
    image.close()
  }
}

export function themeImageError(error: unknown): string {
  if (error instanceof ImageError) return error.message
  if (error instanceof ApiError) {
    if (error.code === 'too_large') return 'Image exceeds the upload limit. Choose a smaller file.'
    if (error.code === 'forbidden' || error.code === 'not_found') return 'You can’t change this image here. Check your access with an administrator.'
  }
  return 'Couldn’t save this image. Check your connection and try again.'
}
