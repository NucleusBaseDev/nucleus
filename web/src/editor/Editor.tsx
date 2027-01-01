import { Extension, type Editor } from '@tiptap/core'
import { NodeSelection, Plugin } from '@tiptap/pm/state'
import { EditorContent, useEditor } from '@tiptap/react'
import { useEffect, useLayoutEffect, useRef, useState, type RefObject } from 'react'
import { SmoothCaret } from './Caret'
import { versionDiff } from './diffMarks'
import { EditableContext, HTMLPreviewContext } from './editable'
import {
  EditorFilesContext,
  FileUploads,
  OPEN_FILE_PICKER,
  setEditorFiles,
  UPLOAD_REFUSED,
  uploadsPending,
  uploadFiles,
  type EditorFiles,
  type OpenFilePicker,
  type UploadRefusedDetail,
} from './files'
import { EDITOR_EXIT, EditorKeys } from './keys'
import { HeadingCopy, setCopyHeading, type CopyHeading } from './headingCopy'
import { insertLink } from './insertLink'
import { LinkPicker } from './LinkPicker'
import { EditorLinksContext, OPEN_LINK_PICKER, type EditorLinks, type LinkPick, type OpenLinkPicker } from './links'
import { LinkSuggestMenu } from './LinkSuggestMenu'
import { closeSuggest, LinkSuggestions, suggestKey } from './linkSuggest'
import { ChoiceCounts, watchChoices } from './choices'
import { docToEditor, editorToDoc } from './mapping'
import { showBlock, watchOutline, type EditorOutline } from './outline'
import { MarkdownPaste, pastesPending, setPasteMarkdown, type PasteMarkdown } from './paste'
import { schemaExtensions } from './schema'
import type { Doc } from './schema/model'
import { setTicks } from './schema/taskItem'
import { closeSlash, SlashCommand, slashKey } from './slash'
import { SlashMenu } from './SlashMenu'
import { Toolbar } from './Toolbar'
import type { DiffMark } from './diffMarks'
import { announce } from '../ui/announce'
import { FileChooser, IMAGE_TYPES, type FileChooserHandle } from '../ui/FileButton'
import { useCaretPlace } from './useCaretPlace'
import { withNodeViews } from './views'
import styles from './Editor.module.css'

export interface NucleusEditorProps {
  /** The tree to start from; later changes to it are ignored (the editor owns its content). */
  initial: Doc
  /** Called after every change with a reader for the current tree (reading costs a walk, so call it lazily). */
  onChange?: (read: () => Doc) => void
  /**
   * Called when uploads or Markdown pastes start or stop being in flight:
   * true while one is, so a host can hold back a send (a comment's Post)
   * that would leave them out.
   */
  onPendingChange?: (pending: boolean) => void
  /** Accessible name of the text area. */
  label: string
  /**
   * Resolves and inserts inline references: live chips, the pages and issues
   * suggested after [[ and @, the `/` menu's Link to page and Link to issue,
   * and the toolbar's Issue button. Read once, when the editor starts.
   */
  links?: EditorLinks
  /**
   * The item's uploaded files: images and attachments load and download
   * through it, and while editable the `/` menu's Image and File, paste and
   * drop upload into it. The `/` items are set when the editor starts.
   */
  files?: EditorFiles
  /**
   * Converts pasted Markdown text into a tree (the server's parser, AD-8):
   * while editable, Markdown pastes as blocks through it. Without it, or
   * when it fails, Markdown pastes as plain text.
   */
  pasteMarkdown?: PasteMarkdown
  /** A block id to scroll into view once the editor starts (a section link's heading); ignored when absent. */
  scrollToBlock?: string
  /** Called with the document's headings once the editor starts, and whenever typing changes them. */
  onOutline?: (outline: EditorOutline) => void
  /**
   * Called with the document's choice lists (schema/choices.ts), null for none,
   * once the editor starts and whenever an option or a choice changes.
   */
  onChoices?: (choices: string | null) => void
  /** Copies a heading for an agent: while reading, each heading has a button for it. Undefined while there is nothing an agent could find. */
  onCopyHeading?: CopyHeading
  /** Not editable: no typing, paste or drop, and no toolbar, menus, pickers or block handles. */
  readOnly?: boolean
  /** Allow active HTML previews in the live editor. */
  allowHTMLPreview?: boolean
  /** Whether task check boxes can be ticked; unless set, only while editable. */
  tickable?: boolean
  /**
   * A page or description being read and edited (not a version snapshot):
   * one test id in both modes, and while read-only it reads as content
   * rather than a text field.
   */
  live?: boolean
  /** Each new value moves focus into the text, once it is editable. */
  focusRequest?: number
  /** Starts with the focus in the text: the request that made `focusRequest` also opened this editor. */
  focusOnStart?: boolean
  /** Esc with nothing left to close in the editable text. */
  onExit?: () => void
  /** What changed in a merged tree, marked in the text (a version comparison). Read once. */
  diff?: DiffMark[]
  /** The test id, when not the default one (a comment's or the comment box's editor beside a description). */
  testId?: string
}

const CHIPS = new Set(['pageLink', 'sectionLink', 'issueRef'])

/** Each editor's links, for its key handling. */
const editorLinks = new WeakMap<Editor, EditorLinks>()

/**
 * Enter on a selected chip opens its target (nothing for a missing one).
 * Handled on the DOM keydown, ahead of ProseMirror: Chrome on Android drops
 * Enter keydowns before keymaps run.
 */
const ChipKeys = Extension.create({
  name: 'chipKeys',
  addProseMirrorPlugins() {
    const editor = this.editor
    return [
      new Plugin({
        props: {
          handleDOMEvents: {
            keydown: (view, event) => {
              // Read-only chips take focus and handle Enter themselves (ChipView).
              if (!view.editable) return false
              if ((event.key !== 'Enter' && event.keyCode !== 13) || event.shiftKey) return false
              const sel = view.state.selection
              const links = editorLinks.get(editor)
              if (!(sel instanceof NodeSelection) || !CHIPS.has(sel.node.type.name) || !links) return false
              event.preventDefault()
              const dom = view.nodeDOM(sel.from)
              if (dom instanceof HTMLElement && dom.hasAttribute('data-missing')) return true
              const a = sel.node.attrs
              if (sel.node.type.name === 'issueRef') links.open({ kind: 'issue', id: a.issueId as string })
              else links.open({ kind: 'page', id: a.pageId as string, blockId: (a.blockId as string | undefined) ?? undefined })
              return true
            },
          },
        },
      }),
    ]
  },
})

/**
 * The Nucleus editor (FR-22..27): one continuous TipTap surface whose JSON
 * is the internal/doc tree, with the `/` menu, the floating toolbar, block
 * handles on tables, images, code, attachments and embeds, the smooth
 * caret, and (with links) live reference chips and the page and issue
 * pickers. No chrome while reading or typing.
 */
export function NucleusEditor({
  initial,
  onChange,
  onPendingChange,
  label,
  links,
  files,
  pasteMarkdown,
  scrollToBlock,
  onOutline,
  onChoices,
  onCopyHeading,
  readOnly = false,
  allowHTMLPreview = true,
  tickable,
  live = false,
  focusRequest = 0,
  focusOnStart = false,
  onExit,
  diff,
  testId,
}: NucleusEditorProps) {
  const host = useRef<HTMLDivElement>(null)
  const change = useRef(onChange)
  useEffect(() => {
    change.current = onChange
  }, [onChange])
  // Read as content, not as a text field.
  const reading = (live && readOnly) || !!diff

  const editor = useEditor({
    extensions: [
      ...withNodeViews(schemaExtensions()),
      SlashCommand.configure({ links: !!links, files: !!files }),
      ...(links ? [LinkSuggestions] : []),
      FileUploads,
      MarkdownPaste,
      EditorKeys,
      SmoothCaret,
      ChipKeys,
      // A comparison holds the choices of both versions: a count of them means nothing.
      ...(diff ? [versionDiff(diff)] : [ChoiceCounts, HeadingCopy]),
    ],
    content: docToEditor(initial),
    editable: !readOnly,
    // The CSP refuses injected <style> tags; the base styles are in proseMirror.css.
    injectCSS: false,
    editorProps: {
      // A live page or description scrolls under the top strip (phone: the item header): the caret stays clear of it, by the same 96px as the box's scroll padding.
      ...(live ? { scrollThreshold: { top: 96, bottom: 0, left: 0, right: 0 }, scrollMargin: { top: 96, bottom: 5, left: 5, right: 5 } } : {}),
      attributes: {
        class: 'nucleus-prose',
        // The caret is the focus cue; what frames the editor may draw the line.
        'data-focus-ring': 'none',
        role: reading ? 'group' : 'textbox',
        'aria-label': label,
        'data-testid': testId ?? (diff ? 'editor-diff' : readOnly && !live ? 'editor-readonly' : 'editor'),
        'data-mode': readOnly ? 'read' : 'edit',
        ...(reading ? {} : { 'aria-multiline': 'true' }),
        ...(readOnly && !reading ? { 'aria-readonly': 'true' } : {}),
      },
    },
    onUpdate: ({ editor: e }) => change.current?.(() => editorToDoc(e.getJSON())),
  })

  // Read-only can change while mounted (edit mode, an in-flight restore: typing
  // then would be lost). No update event: nothing changed that needs saving.
  useLayoutEffect(() => {
    if (!editor || editor.isDestroyed) return
    if (editor.isEditable !== !readOnly) editor.setEditable(!readOnly, false)
    if (readOnly && slashKey.getState(editor.state)?.active) closeSlash(editor)
    if (readOnly && suggestKey.getState(editor.state)?.active) closeSuggest(editor)
  }, [editor, readOnly])

  const ticks = tickable ?? !readOnly
  useLayoutEffect(() => {
    if (editor && !editor.isDestroyed) setTicks(editor, ticks)
  }, [editor, ticks])

  // A request made before this editor mounted (a reload or restore) is not repeated.
  const focused = useRef(focusOnStart ? undefined : focusRequest)
  useEffect(() => {
    if (!editor || editor.isDestroyed || readOnly || focusRequest === focused.current) return
    focused.current = focusRequest
    editor.view.focus()
  }, [editor, focusRequest, readOnly])

  const exit = useRef(onExit)
  useEffect(() => {
    exit.current = onExit
  }, [onExit])
  useEffect(() => {
    if (!editor) return
    const dom = editor.view.dom
    const onEscape = (e: Event) => {
      if (!exit.current) return
      e.preventDefault()
      exit.current()
    }
    dom.addEventListener(EDITOR_EXIT, onEscape)
    return () => dom.removeEventListener(EDITOR_EXIT, onEscape)
  }, [editor])

  useEffect(() => {
    if (!editor) return
    if (links) editorLinks.set(editor, links)
    else editorLinks.delete(editor)
  }, [editor, links])

  useEffect(() => {
    if (editor && !editor.isDestroyed) setEditorFiles(editor, files)
  }, [editor, files])

  const pendingChange = useRef(onPendingChange)
  useEffect(() => {
    pendingChange.current = onPendingChange
  }, [onPendingChange])
  useEffect(() => {
    if (!editor) return
    let last = false
    const check = () => {
      const now = !editor.isDestroyed && (uploadsPending(editor.state) > 0 || pastesPending(editor.state) > 0)
      if (now === last) return
      last = now
      pendingChange.current?.(now)
    }
    editor.on('transaction', check)
    return () => {
      editor.off('transaction', check)
      if (last) pendingChange.current?.(false)
    }
  }, [editor])

  useEffect(() => {
    if (editor && !editor.isDestroyed) setPasteMarkdown(editor, pasteMarkdown)
  }, [editor, pasteMarkdown])

  useLayoutEffect(() => {
    if (editor && !editor.isDestroyed) setCopyHeading(editor, onCopyHeading)
  }, [editor, onCopyHeading])

  const outlineChange = useRef(onOutline)
  useEffect(() => {
    outlineChange.current = onOutline
  }, [onOutline])
  const outlined = !!onOutline
  useEffect(() => {
    if (editor && outlined) return watchOutline(editor, (outline) => outlineChange.current?.(outline))
  }, [editor, outlined])

  const choicesChange = useRef(onChoices)
  useEffect(() => {
    choicesChange.current = onChoices
  }, [onChoices])
  const chosen = !!onChoices
  useEffect(() => {
    if (editor && chosen) return watchChoices(editor, (choices) => choicesChange.current?.(choices))
  }, [editor, chosen])

  // A section link's heading: scrolled to each time it changes (another
  // section link to the open page); a heading that is gone leaves the page
  // where it is (at its top when just opened).
  const scrolled = useRef<string | undefined>(undefined)
  useEffect(() => {
    if (!editor || scrolled.current === scrollToBlock) return
    scrolled.current = scrollToBlock
    if (!scrollToBlock) return
    showBlock(editor, scrollToBlock)
  }, [editor, scrollToBlock])

  const body = (
    <EditableContext.Provider value={!readOnly}>
      <HTMLPreviewContext.Provider value={allowHTMLPreview && !diff && (!readOnly || live)}>
      <div className="nucleus-editor" data-full-width="" data-diff={diff ? '' : undefined} data-live={live || undefined} ref={host} data-readonly={readOnly || undefined}>
        <EditorContent editor={editor} className="nucleus-editor-content" data-testid="editor-content" />
        {editor && !readOnly && <Toolbar editor={editor} host={host} links={!!links} />}
        {editor && !readOnly && <SlashMenu editor={editor} host={host} />}
        {editor && links && !readOnly && <LinkSuggestMenu editor={editor} host={host} links={links} />}
        {editor && links && !readOnly && <EditorPicker editor={editor} host={host} links={links} />}
        {editor && files && !readOnly && <UploadChooser editor={editor} />}
        {editor && files && <UploadRefusal editor={editor} host={host} />}
      </div>
      </HTMLPreviewContext.Provider>
    </EditableContext.Provider>
  )
  const withFiles = files ? <EditorFilesContext.Provider value={files}>{body}</EditorFilesContext.Provider> : body
  return links ? <EditorLinksContext.Provider value={links}>{withFiles}</EditorLinksContext.Provider> : withFiles
}

/** The system file chooser the `/` menu's Image and File open; the chosen files upload at the caret. */
function UploadChooser({ editor }: { editor: Editor }) {
  const chooser = useRef<FileChooserHandle>(null)
  const at = useRef(0)
  useEffect(() => {
    const dom = editor.view.dom
    const onOpen = (e: Event) => {
      const d = (e as CustomEvent<OpenFilePicker>).detail
      at.current = editor.state.selection.from
      chooser.current?.open(d.kind === 'image' ? IMAGE_TYPES : '')
    }
    dom.addEventListener(OPEN_FILE_PICKER, onOpen)
    return () => dom.removeEventListener(OPEN_FILE_PICKER, onOpen)
  }, [editor])
  return (
    <FileChooser
      ref={chooser}
      data-testid="editor-file-input"
      onChoose={(chosen) => {
        if (editor.isDestroyed) return
        editor.view.focus()
        uploadFiles(editor, chosen, Math.min(at.current, editor.state.doc.content.size))
      }}
    />
  )
}

/** A refused upload's message, shown by where the file was to go and announced; it clears on the next edit or after a while. */
function UploadRefusal({ editor, host }: { editor: Editor; host: RefObject<HTMLDivElement | null> }) {
  const [refusal, setRefusal] = useState<{ message: string; seq: number; left: number; top: number } | null>(null)
  const seq = useRef(0)
  useEffect(() => {
    const dom = editor.view.dom
    const onRefused = (e: Event) => {
      const d = (e as CustomEvent<UploadRefusedDetail>).detail
      announce(d.message, 'assertive')
      let at = { left: 0, top: 0 }
      if (host.current && !editor.isDestroyed) {
        const b = host.current.getBoundingClientRect()
        const c = editor.view.coordsAtPos(Math.min(d.pos, editor.state.doc.content.size))
        at = { left: Math.max(0, Math.min(c.left - b.left, b.width - 280)), top: c.bottom - b.top + 6 }
      }
      setRefusal({ message: d.message, seq: ++seq.current, ...at })
    }
    dom.addEventListener(UPLOAD_REFUSED, onRefused)
    return () => dom.removeEventListener(UPLOAD_REFUSED, onRefused)
  }, [editor, host])
  useEffect(() => {
    if (!refusal) return
    const clear = () => setRefusal(null)
    const timer = setTimeout(clear, 8000)
    const onUpdate = ({ transaction }: { transaction: { docChanged: boolean } }) => {
      if (transaction.docChanged) clear()
    }
    editor.on('update', onUpdate)
    return () => {
      clearTimeout(timer)
      editor.off('update', onUpdate)
    }
  }, [editor, refusal])
  if (!refusal) return null
  return (
    <div className={styles.uploadRefusal} style={{ left: refusal.left, top: refusal.top }} data-testid="upload-refusal">
      {refusal.message}
    </div>
  )
}

type Open = OpenLinkPicker & { from: number; to: number }

/** The page or issue picker opened from the `/` menu or the toolbar, anchored at the caret; Enter inserts a chip. */
function EditorPicker({ editor, host, links }: { editor: Editor; host: RefObject<HTMLDivElement | null>; links: EditorLinks }) {
  const [open, setOpen] = useState<Open | null>(null)
  const { ref: box, style, above } = useCaretPlace({ editor, host, open: !!open, from: open?.from ?? 0 })

  useEffect(() => {
    const dom = editor.view.dom
    const onOpen = (e: Event) => {
      const d = (e as CustomEvent<OpenLinkPicker>).detail
      const { from, to } = editor.state.selection
      setOpen({ ...d, from, to })
    }
    dom.addEventListener(OPEN_LINK_PICKER, onOpen)
    return () => dom.removeEventListener(OPEN_LINK_PICKER, onOpen)
  }, [editor])

  if (!open) return null

  const close = (refocus = true) => {
    setOpen(null)
    if (refocus && !editor.isDestroyed) {
      editor.view.focus()
      editor.commands.setTextSelection(Math.min(open.to, editor.state.doc.content.size))
    }
  }
  const insert = (p: LinkPick) => {
    setOpen(null)
    insertLink(editor, open, p)
  }

  return (
    <LinkPicker
      mode={open.mode}
      links={links}
      initialQuery={open.query ?? ''}
      sections={open.mode === 'page'}
      onPick={insert}
      onClose={(how) => close(how === 'cancel')}
      pickerRef={box}
      className={styles.caretPicker}
      // Unplaced, it is transparent rather than hidden, so its field can take focus at once.
      style={style ?? { left: 0, top: 0, opacity: 0 }}
      data-above={above}
    />
  )
}
