import { Editor } from '@tiptap/core'
import { TextSelection } from '@tiptap/pm/state'
import { afterEach, expect, it } from 'vitest'
import { subscribeAnnouncer } from '../ui/announce'
import { FileUploads, setEditorFiles, UPLOAD_REFUSED, uploadFiles, uploadsPending, type EditorFiles, type UploadedFile, type UploadRefusedDetail } from './files'
import { schemaExtensions } from './schema'
import { isImageURL } from './schema/media'
import { filterSlashItems, SlashCommand } from './slash'

let editor: Editor | undefined
afterEach(() => editor?.destroy())

const FILE_ID = '019a0000-0000-7000-8000-0000000000f1'

function make(content = '<p>before</p><p></p>', files = true) {
  editor = new Editor({
    element: document.createElement('div'),
    extensions: [...schemaExtensions(), SlashCommand.configure({ files }), FileUploads],
    content,
  })
  return editor
}

/** A host whose uploads settle when the test says. */
function host(e: Editor) {
  const pending: { resolve: (f: UploadedFile) => void; reject: (err: Error) => void }[] = []
  const files: EditorFiles = {
    url: (id) => `/files/o/${id}?page=p`,
    useFile: () => undefined,
    upload: () => new Promise((resolve, reject) => pending.push({ resolve, reject })),
    limit: 100,
  }
  setEditorFiles(e, files)
  return pending
}

const settle = () => new Promise((r) => setTimeout(r, 0))
const caretAtEnd = (e: Editor) => e.view.dispatch(e.state.tr.setSelection(TextSelection.atEnd(e.state.doc)))

it('offers Image and File in the slash menu only with files', () => {
  const e = make('<p></p>', true)
  const ids = (files: boolean) => filterSlashItems('', e.state, false, files).map((i) => i.id)
  expect(ids(true)).toEqual(expect.arrayContaining(['image', 'file']))
  expect(ids(false)).not.toContain('image')
  expect(ids(false)).not.toContain('file')
  expect(filterSlashItems('upload', e.state, false, true).map((i) => i.id)).toEqual(['image', 'file'])
})

it('turns an uploaded image into an image block in the empty line it went to', async () => {
  const e = make()
  const pending = host(e)
  caretAtEnd(e)
  uploadFiles(e, [new File(['x'], 'shot.png', { type: 'image/png' })], e.state.selection.from)
  expect(e.view.dom.parentElement?.querySelector('[data-testid="upload-pending"]')?.textContent).toBe('Uploading shot.png…')
  pending[0].resolve({ id: FILE_ID, name: 'shot.png', image: true })
  await settle()
  const content = e.getJSON().content ?? []
  expect(content.map((n) => n.type)).toEqual(['paragraph', 'image'])
  expect(content[1].attrs?.src).toBe(`nucleus://file/${FILE_ID}`)
  expect(e.view.dom.querySelector('[data-testid="upload-pending"]')).toBeNull()
})

it('adds any other file as an attachment after text, keeping the text', async () => {
  const e = make('<p>keep me</p>')
  const pending = host(e)
  caretAtEnd(e)
  uploadFiles(e, [new File(['x'], 'spec.pdf', { type: 'application/pdf' })], e.state.selection.from)
  // Typing while it uploads keeps the placeholder where it was.
  e.commands.insertContent(' more')
  pending[0].resolve({ id: FILE_ID, name: 'spec.pdf', image: false })
  await settle()
  const content = e.getJSON().content ?? []
  expect(content.map((n) => n.type)).toEqual(['paragraph', 'attachment'])
  expect(content[1].attrs?.fileId).toBe(FILE_ID)
  expect(e.getText()).toContain('keep me more')
})

it('reports a refused upload by where it was going, and inserts nothing', async () => {
  const e = make()
  const pending = host(e)
  const seen: UploadRefusedDetail[] = []
  e.view.dom.addEventListener(UPLOAD_REFUSED, (ev) => seen.push((ev as CustomEvent<UploadRefusedDetail>).detail))
  caretAtEnd(e)
  const at = e.state.selection.from
  const before = JSON.stringify(e.getJSON())
  uploadFiles(e, [new File(['x'], 'clip.mp4', { type: 'video/mp4' })], at)
  pending[0].reject(new Error('Videos can’t be uploaded. Paste a link instead.'))
  await settle()
  expect(seen).toEqual([{ message: 'Videos can’t be uploaded. Paste a link instead.', pos: at }])
  expect(JSON.stringify(e.getJSON())).toBe(before)
})

it('does nothing without the host’s files', () => {
  const e = make()
  uploadFiles(e, [new File(['x'], 'a.png', { type: 'image/png' })], 1)
  expect(e.view.dom.querySelector('[data-testid="upload-pending"]')).toBeNull()
})

it('tells a pasted https image URL', () => {
  expect(isImageURL('https://example.com/a/diagram.PNG')).toBe(true)
  expect(isImageURL('https://example.com/a.webp?x=1')).toBe(true)
  expect(isImageURL('http://example.com/a.png')).toBe(false)
  expect(isImageURL('https://example.com/a.svg')).toBe(false)
  expect(isImageURL('https://example.com/page')).toBe(false)
  expect(isImageURL('see https://example.com/a.png')).toBe(false)
})

/** Runs the editor's paste handlers with clipboard text (jsdom has no DataTransfer). */
function paste(e: Editor, text: string, files: File[] = []) {
  const event = {
    clipboardData: { getData: (t: string) => (t === 'text/plain' ? text : ''), files },
    preventDefault() {},
  } as unknown as ClipboardEvent
  return e.view.someProp('handlePaste', (f) => f(e.view, event, e.state.doc.slice(0, 0)))
}

it('makes a lone https image URL pasted on an empty line an image', () => {
  const e = make('<p>text</p><p></p>')
  caretAtEnd(e)
  expect(paste(e, 'https://example.com/flow.png')).toBe(true)
  const content = e.getJSON().content ?? []
  expect(content.map((n) => n.type)).toEqual(['paragraph', 'image'])
  expect(content[1].attrs?.src).toBe('https://example.com/flow.png')
})

it('leaves an http image URL, or one inside text, to the usual paste', () => {
  const e = make('<p>text</p><p></p>')
  caretAtEnd(e)
  expect(paste(e, 'http://example.com/flow.png')).toBeFalsy()
  const f = make('<p>text</p>')
  caretAtEnd(f)
  expect(paste(f, 'https://example.com/flow.png')).toBeFalsy()
})

it('uploads pasted files only when the clipboard holds no text', async () => {
  const e = make()
  const pending = host(e)
  caretAtEnd(e)
  const png = new File(['x'], 'shot.png', { type: 'image/png' })
  expect(paste(e, 'copied words', [png])).toBeFalsy()
  expect(pending).toHaveLength(0)
  expect(paste(e, '', [png])).toBe(true)
  expect(pending).toHaveLength(1)
})

/** Collects what is announced until the test ends. */
function announced() {
  const said: string[] = []
  const stop = subscribeAnnouncer((text) => said.push(text))
  afterEach(stop)
  return said
}

it('counts uploads in flight, so a host can hold back a send, and lands every file of one drop', async () => {
  const e = make()
  const pending = host(e)
  caretAtEnd(e)
  expect(uploadsPending(e.state)).toBe(0)
  uploadFiles(e, [new File(['x'], 'a.png'), new File(['y'], 'b.pdf')], e.state.selection.from)
  expect(uploadsPending(e.state)).toBe(2)
  pending[0].resolve({ id: FILE_ID, name: 'a.png', image: true })
  await settle()
  expect(uploadsPending(e.state)).toBe(1)
  // The second file's spot was the empty line the first filled: it still lands.
  pending[1].resolve({ id: '019a0000-0000-7000-8000-0000000000f2', name: 'b.pdf', image: false })
  await settle()
  expect(uploadsPending(e.state)).toBe(0)
  expect((e.getJSON().content ?? []).map((n) => n.type)).toEqual(['paragraph', 'image', 'attachment'])
})

it('says a file finished after its editor closed was not added', async () => {
  const said = announced()
  const e = make()
  const pending = host(e)
  caretAtEnd(e)
  uploadFiles(e, [new File(['x'], 'late.png')], e.state.selection.from)
  e.destroy()
  pending[0].resolve({ id: FILE_ID, name: 'late.png', image: true })
  await settle()
  expect(said.some((t) => t.startsWith('late.png wasn’t added'))).toBe(true)
})

it('inserts nothing into an editor that left edit mode, and says so', async () => {
  const said = announced()
  const e = make()
  const pending = host(e)
  caretAtEnd(e)
  uploadFiles(e, [new File(['x'], 'late.pdf')], e.state.selection.from)
  e.setEditable(false, false)
  pending[0].resolve({ id: FILE_ID, name: 'late.pdf', image: false })
  await settle()
  expect((e.getJSON().content ?? []).map((n) => n.type)).not.toContain('attachment')
  expect(uploadsPending(e.state)).toBe(0)
  expect(said.some((t) => t.startsWith('late.pdf wasn’t added'))).toBe(true)
})
