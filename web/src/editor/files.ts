import { Extension, type Editor } from '@tiptap/core'
import { Fragment, type Node as PMNode } from '@tiptap/pm/model'
import { Plugin, PluginKey, TextSelection, type EditorState } from '@tiptap/pm/state'
import { Decoration, DecorationSet, type EditorView } from '@tiptap/pm/view'
import { createContext, useContext } from 'react'
import { announce } from '../ui/announce'

// Uploaded files in the editor (FR-25..FR-27): images and attachments from
// the `/` menu, paste and drop. The screen hosting an editor supplies
// EditorFiles for its page or issue from the data layer, so the editor
// never fetches; without it, uploads are not offered and uploaded images
// and attachments show their frame.

/** A file as an attachment card shows it: size and type already worded. */
export type EditorFileMeta = { name: string; size: string; type: string }

/** An upload's result: `image` when it shows inline as an image. */
export type UploadedFile = { id: string; name: string; image: boolean }

export interface EditorFiles {
  /** Where the browser loads the file (an image's src, a download's href). */
  url(fileId: string): string
  /** Hook: the file's name, size and type; undefined while loading, null when missing or not accessible. */
  useFile(fileId: string): EditorFileMeta | null | undefined
  /** Uploads a file into the item; rejects with an Error whose message is the copy to show (nothing is sent when it is refused before). */
  upload(file: File): Promise<UploadedFile>
  /** The instance upload limit in bytes, once known. */
  limit: number | undefined
}

export const EditorFilesContext = createContext<EditorFiles | null>(null)

export const useEditorFiles = () => useContext(EditorFilesContext)

/** Asks the editor to open the file chooser at the selection (slash menu). */
export const OPEN_FILE_PICKER = 'nucleus-open-file-picker'
export type OpenFilePicker = { kind: 'image' | 'file' }

export function openFilePicker(dom: HTMLElement, detail: OpenFilePicker) {
  dom.dispatchEvent(new CustomEvent<OpenFilePicker>(OPEN_FILE_PICKER, { detail }))
}

/** Tells the editor an upload was refused, with the copy and where. */
export const UPLOAD_REFUSED = 'nucleus-upload-refused'
export type UploadRefusedDetail = { message: string; pos: number }

/** Whether the editor's host supplies files (uploads and served images). */
export function filesOn(editor: Editor): boolean {
  return !!uploaders.get(editor)
}

const uploaders = new WeakMap<Editor, EditorFiles>()

/** Connects an editor to its host's files (Editor.tsx). */
export function setEditorFiles(editor: Editor, files: EditorFiles | undefined) {
  if (files) uploaders.set(editor, files)
  else uploaders.delete(editor)
}

/** The block an uploaded file becomes: an image of the file, or its attachment card. */
export function fileBlock(state: EditorState, f: UploadedFile): PMNode {
  return f.image
    ? state.schema.nodes.image.create({ src: `nucleus://file/${f.id}`, alt: '', title: '' })
    : state.schema.nodes.attachment.create({ fileId: f.id })
}

/**
 * Where a block goes for a position: it replaces the empty paragraph at pos
 * when it may, else goes after the nearest ancestor that can hold it, or at
 * pos itself between blocks. Null when nothing can hold it.
 */
export function blockTarget(state: EditorState, pos: number, frag: Fragment): { from: number; to: number } | null {
  const $pos = state.doc.resolve(Math.max(0, Math.min(pos, state.doc.content.size)))
  const d = $pos.depth
  if (!$pos.parent.inlineContent && $pos.parent.canReplace($pos.index(), $pos.index(), frag)) return { from: $pos.pos, to: $pos.pos }
  const block = $pos.parent
  if (block.type.name === 'paragraph' && block.content.size === 0 && d >= 1) {
    const i = $pos.index(d - 1)
    if ($pos.node(d - 1).canReplace(i, i + 1, frag)) return { from: $pos.before(d), to: $pos.after(d) }
  }
  for (let depth = d; depth >= 1; depth--) {
    const i = $pos.index(depth - 1) + 1
    if ($pos.node(depth - 1).canReplace(i, i, frag)) return { from: $pos.after(depth), to: $pos.after(depth) }
  }
  return null
}

// ---- uploads in flight --------------------------------------------------------

const uploadKey = new PluginKey<DecorationSet>('uploads')
type UploadMeta = { add: { id: string; pos: number; name: string } } | { remove: string }

function pendingWidget(name: string) {
  const el = document.createElement('span')
  el.className = 'nb-upload-pending'
  el.setAttribute('contenteditable', 'false')
  el.setAttribute('data-testid', 'upload-pending')
  el.textContent = `Uploading ${name}…`
  return el
}

/** How many uploads are in flight in the editor: a host holds back a send (a comment's Post) until none are. */
export function uploadsPending(state: EditorState): number {
  return uploadKey.getState(state)?.find().length ?? 0
}

/** Says a finished upload went nowhere: its editor closed or left edit mode first. */
function notAdded(name: string) {
  announce(`${name} wasn’t added: the editor closed before the upload finished.`, 'assertive')
}

function placeholderPos(state: EditorState, id: string): number | null {
  const found = uploadKey.getState(state)?.find(undefined, undefined, (spec) => spec.id === id) ?? []
  return found.length ? found[0].from : null
}

let uploadSeq = 0

/**
 * Uploads files at a position: each shows "Uploading name…" there (kept in
 * place while the text changes) and becomes an image or attachment block
 * once stored; a refusal is shown near the position and announced.
 */
export function uploadFiles(editor: Editor, files: File[], pos: number) {
  const host = uploaders.get(editor)
  if (!host) return
  for (const file of files) {
    const id = `u${++uploadSeq}`
    const view = editor.view
    view.dispatch(view.state.tr.setMeta(uploadKey, { add: { id, pos, name: file.name || 'file' } } satisfies UploadMeta))
    const name = file.name || 'file'
    host.upload(file).then(
      (f) => {
        // A comment posted, an editor left: the file must not vanish unsaid.
        if (editor.isDestroyed) return notAdded(name)
        const at = placeholderPos(view.state, id)
        let tr = view.state.tr.setMeta(uploadKey, { remove: id } satisfies UploadMeta)
        let added = false
        if (at !== null && view.editable) {
          const node = fileBlock(view.state, f)
          const target = blockTarget(view.state, at, Fragment.from(node))
          if (target) {
            tr = tr.replaceWith(target.from, target.to, node)
            const after = tr.mapping.map(target.to)
            tr.setSelection(TextSelection.near(tr.doc.resolve(Math.min(after, tr.doc.content.size)), 1))
            added = true
          }
        }
        view.dispatch(added ? tr.scrollIntoView() : tr)
        if (!added) notAdded(name)
      },
      (err: unknown) => {
        const message = err instanceof Error && err.message ? err.message : 'Couldn’t upload the file. Try again.'
        if (editor.isDestroyed) return announce(message, 'assertive')
        const at = placeholderPos(view.state, id) ?? pos
        view.dispatch(view.state.tr.setMeta(uploadKey, { remove: id } satisfies UploadMeta))
        view.dom.dispatchEvent(new CustomEvent<UploadRefusedDetail>(UPLOAD_REFUSED, { detail: { message, pos: at } }))
      },
    )
  }
}

function droppedFiles(list: FileList | null | undefined): File[] {
  return list ? Array.from(list) : []
}

/** Pasted files: only when the clipboard holds no text, so copied text with a rendering of it pastes as text. */
function pastedFiles(event: ClipboardEvent): File[] {
  const data = event.clipboardData
  if (!data || (data.getData('text/plain') ?? '').trim() !== '') return []
  return droppedFiles(data.files)
}

/** Uploads on paste and drop, and the in-flight placeholders. */
export const FileUploads = Extension.create({
  name: 'fileUploads',

  addProseMirrorPlugins() {
    const editor = this.editor
    return [
      new Plugin<DecorationSet>({
        key: uploadKey,
        state: {
          init: () => DecorationSet.empty,
          apply(tr, set) {
            if (tr.docChanged && set !== DecorationSet.empty) {
              // A placeholder whose spot is replaced (the empty line another
              // upload of the same drop filled, a deleted selection) moves
              // past that edit instead of being dropped with it.
              const kept = set.find().map((d) => {
                const r = tr.mapping.mapResult(d.from, -1)
                const pos = r.deleted ? tr.mapping.map(d.from, 1) : r.pos
                return Decoration.widget(pos, () => pendingWidget(d.spec.name as string), d.spec)
              })
              set = DecorationSet.create(tr.doc, kept)
            }
            const meta = tr.getMeta(uploadKey) as UploadMeta | undefined
            if (meta && 'add' in meta) {
              const w = Decoration.widget(meta.add.pos, () => pendingWidget(meta.add.name), { id: meta.add.id, name: meta.add.name, side: -1 })
              set = set.add(tr.doc, [w])
            } else if (meta && 'remove' in meta) {
              set = set.remove(set.find(undefined, undefined, (spec) => spec.id === meta.remove))
            }
            return set
          },
        },
        props: {
          decorations: (state) => uploadKey.getState(state),
          handlePaste: (view: EditorView, event: ClipboardEvent) => {
            if (!view.editable || !filesOn(editor)) return false
            const files = pastedFiles(event)
            if (!files.length) return false
            event.preventDefault()
            uploadFiles(editor, files, view.state.selection.from)
            return true
          },
          handleDrop: (view: EditorView, event: DragEvent, _slice, moved: boolean) => {
            if (moved || !view.editable || !filesOn(editor)) return false
            const files = droppedFiles(event.dataTransfer?.files)
            if (!files.length) return false
            event.preventDefault()
            const at = view.posAtCoords({ left: event.clientX, top: event.clientY })?.pos ?? view.state.selection.from
            uploadFiles(editor, files, at)
            return true
          },
        },
      }),
    ]
  },
})
