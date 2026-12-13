// Uploaded files (FR-25..FR-27, AD-20) in the AD-16 data layer: uploads,
// a file's metadata and serving URL, the instance upload limit, and the
// copy for a refused upload. A file is always read through the page or
// issue it is shown in: the server serves it only when that item refers to
// it and the user can read the item.

import { useQuery } from '@tanstack/react-query'
import { ApiError, getJSON, postRaw } from './client'

/** The page or issue a file is uploaded into, or read through. */
export type FileItem = { kind: 'page' | 'issue'; id: string }

/** A file as uploads and metadata reads return it. `ref` is what content writes. */
export type FileInfo = { id: string; name: string; size: number; contentType: string; ref: string }

const itemQuery = (item: FileItem) => `${item.kind}=${encodeURIComponent(item.id)}`

/** Where the browser loads a file's bytes (images, downloads). */
export const fileUrl = (orgId: string, fileId: string, item: FileItem) =>
  `/files/${encodeURIComponent(orgId)}/${encodeURIComponent(fileId)}?${itemQuery(item)}`

export const filesKeys = {
  meta: (orgId: string, fileId: string, item: FileItem) => ['file', orgId, fileId, item.kind, item.id] as const,
  // Under 'settings': a settings change refreshes it (data/settings.ts).
  limit: () => ['settings', 'upload-limit'] as const,
}

/** A file's name, size and type through an item; null once refused or gone, undefined while loading. */
export function useFileMeta(orgId: string, fileId: string, item: FileItem, enabled = true): FileInfo | null | undefined {
  const q = useQuery({
    queryKey: filesKeys.meta(orgId, fileId, item),
    queryFn: ({ signal }) =>
      getJSON<{ file: FileInfo }>(`/api/v1/o/${encodeURIComponent(orgId)}/files/${encodeURIComponent(fileId)}?${itemQuery(item)}`, signal).then(
        (r) => r.file,
      ),
    enabled: enabled && !!fileId,
    staleTime: 5 * 60_000,
    retry: (n, err) => !(err instanceof ApiError && err.status >= 400 && err.status < 500) && n < 1,
  })
  if (q.isError) return null
  return q.data
}

/** The instance upload limit in bytes; undefined until read. */
export function useUploadLimit(enabled = true): number | undefined {
  const q = useQuery({
    queryKey: filesKeys.limit(),
    queryFn: ({ signal }) => getJSON<{ limit: number }>('/api/v1/upload-limit', signal).then((r) => r.limit),
    enabled,
    staleTime: 60_000,
  })
  return q.data
}

/** A size for people: 12 B, 312 KB, 1.5 MB, 25 MB (binary units, as the limit is set). */
export function formatBytes(n: number): string {
  if (!Number.isFinite(n) || n < 0) return ''
  if (n < 1024) return `${n} B`
  const units = ['KB', 'MB', 'GB']
  let v = n / 1024
  let u = 0
  while (v >= 1024 && u < units.length - 1) {
    v /= 1024
    u++
  }
  const s = v >= 10 || Number.isInteger(v) ? String(Math.round(v)) : v.toFixed(1).replace(/\.0$/, '')
  return `${s} ${units[u]}`
}

const VIDEO_EXT = /\.(mp4|m4v|mov|qt|webm|mkv|avi|wmv|flv|mpe?g|mpe|3gp|3g2|ogv|m2ts|mts|f4v|asf|vob)$/i

/** Whether a file is a video, by its type or its name: videos can't be uploaded (FR-26). */
export const isVideoFile = (f: { name: string; type: string }) => /^video\//i.test(f.type) || VIDEO_EXT.test(f.name)

/** Raster images show inline as an image block; anything else is an attachment. */
export const isRasterImage = (f: { type: string }) => /^image\/(png|jpeg|gif|webp|avif)$/i.test(f.type)

export const VIDEO_COPY = 'Videos can’t be uploaded. Paste a link instead.'
export const tooLargeCopy = (limit: number) => `This file is over the ${formatBytes(limit)} upload limit.`

/** Why a file can't be uploaded, before anything is sent; null when it may be. */
export function uploadRefusal(f: { name: string; type: string; size: number }, limit: number | undefined): string | null {
  if (isVideoFile(f)) return VIDEO_COPY
  if (limit !== undefined && f.size > limit) return tooLargeCopy(limit)
  return null
}

/** UI copy for a refused upload. */
export function uploadErrorCopy(err: unknown, limit?: number): string {
  if (err instanceof ApiError) {
    switch (err.code) {
      case 'validation':
        if (err.details?.reason === 'video') return VIDEO_COPY
        break
      case 'too_large': {
        const l = typeof err.details?.limit === 'number' ? err.details.limit : limit
        return l ? tooLargeCopy(l) : 'This file is over the upload limit.'
      }
      case 'forbidden':
      case 'not_found':
        return 'You can’t add files here.'
      case 'trashed':
        return 'This item is in the trash.'
    }
  }
  return 'Couldn’t upload the file. Try again.'
}

/** The refusal of an upload the client stopped before sending it. */
export class UploadRefused extends Error {
  constructor(message: string) {
    super(message)
    this.name = 'UploadRefused'
  }
}

/**
 * Uploads a file into a page or issue: checked first against the limit and
 * for video (then nothing is sent), then sent as the raw body. Rejects with
 * an Error whose message is the copy to show.
 */
export async function uploadFile(orgId: string, item: FileItem, file: File, limit: number | undefined, signal?: AbortSignal): Promise<FileInfo> {
  const refusal = uploadRefusal(file, limit)
  if (refusal) throw new UploadRefused(refusal)
  const q = new URLSearchParams({ [item.kind]: item.id, name: file.name || 'file' })
  try {
    const r = await postRaw<{ file: FileInfo }>(`/api/v1/o/${encodeURIComponent(orgId)}/files?${q}`, file, file.type, signal)
    return r.file
  } catch (err) {
    if (err instanceof DOMException && err.name === 'AbortError') throw err
    throw new UploadRefused(uploadErrorCopy(err, limit))
  }
}
