import { useMemo } from 'react'
import { fileUrl, formatBytes, isRasterImage, uploadFile, useFileMeta, useUploadLimit, type FileItem } from '../../data/files'
import type { EditorFiles } from '../../editor/files'

/** A file type for people: the subtype of a media type, upper-cased (PDF, PNG, ZIP), else "File". */
export function typeLabel(contentType: string, name: string): string {
  const ext = /\.([a-z0-9]{1,8})$/i.exec(name)?.[1]
  if (ext) return ext.toUpperCase()
  const sub = /^[a-z]+\/([a-z0-9.+-]+)/i.exec(contentType)?.[1]
  if (!sub || sub === 'octet-stream') return 'File'
  return sub.replace(/^(x-|vnd\.)/, '').split(/[.+]/)[0].toUpperCase()
}

/**
 * The editor's files for a page or issue (FR-25..FR-27): images and
 * downloads load through the item, uploads go into it, checked first
 * against the instance limit. Without an item (a version preview of a
 * trashed item, say) there are no files.
 */
export function useEditorFilesFor(orgId: string, item: FileItem | undefined, canUpload = true): EditorFiles | undefined {
  const limit = useUploadLimit(!!item && canUpload)
  const kind = item?.kind
  const id = item?.id
  return useMemo<EditorFiles | undefined>(() => {
    if (!kind || !id) return undefined
    const it: FileItem = { kind, id }
    return {
      url: (fileId) => fileUrl(orgId, fileId, it),
      useFile(fileId) {
        const meta = useFileMeta(orgId, fileId, it)
        return meta ? { name: meta.name, size: formatBytes(meta.size), type: typeLabel(meta.contentType, meta.name) } : meta
      },
      async upload(file) {
        const f = await uploadFile(orgId, it, file, limit)
        return { id: f.id, name: f.name, image: isRasterImage({ type: f.contentType }) }
      },
      limit,
    }
  }, [orgId, kind, id, limit])
}
