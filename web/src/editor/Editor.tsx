import { EditorContent, useEditor } from '@tiptap/react'
import { useEffect, useRef } from 'react'
import { SmoothCaret } from './Caret'
import { EditorKeys } from './keys'
import { docToEditor, editorToDoc } from './mapping'
import { schemaExtensions } from './schema'
import type { Doc } from './schema/model'
import { SlashCommand } from './slash'
import { SlashMenu } from './SlashMenu'
import { Toolbar } from './Toolbar'
import { withNodeViews } from './views'
import './editor.css'

export interface NucleusEditorProps {
  /** The tree to start from; later changes to it are ignored (the editor owns its content). */
  initial: Doc
  /** Called after every change with a reader for the current tree (reading costs a walk, so call it lazily). */
  onChange?: (read: () => Doc) => void
  /** Accessible name of the text area. */
  label: string
}

/**
 * The Nucleus editor (FR-22..27): one continuous TipTap surface whose JSON
 * is the internal/doc tree, with the `/` menu, the floating toolbar, block
 * handles on tables, images, code, attachments and embeds, and the smooth
 * caret. No chrome while reading or typing.
 */
export function NucleusEditor({ initial, onChange, label }: NucleusEditorProps) {
  const host = useRef<HTMLDivElement>(null)
  const change = useRef(onChange)
  useEffect(() => {
    change.current = onChange
  }, [onChange])

  const editor = useEditor({
    extensions: [...withNodeViews(schemaExtensions()), SlashCommand, EditorKeys, SmoothCaret],
    content: docToEditor(initial),
    editorProps: {
      attributes: {
        class: 'nucleus-prose',
        role: 'textbox',
        'aria-multiline': 'true',
        'aria-label': label,
        'data-testid': 'editor',
      },
    },
    onUpdate: ({ editor: e }) => change.current?.(() => editorToDoc(e.getJSON())),
  })

  return (
    <div className="nucleus-editor" ref={host}>
      <EditorContent editor={editor} className="nucleus-editor-content" />
      {editor && <Toolbar editor={editor} host={host} />}
      {editor && <SlashMenu editor={editor} host={host} />}
    </div>
  )
}
